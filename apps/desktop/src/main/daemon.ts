import { execFile, spawn, type ChildProcess } from 'node:child_process';
import path from 'node:path';
import { promisify } from 'node:util';
import type { DaemonConnection, DaemonState } from '../shared/ipc';

const execFileAsync = promisify(execFile);

const BACKOFF_START_MS = 250;
const BACKOFF_CAP_MS = 4_000;
// A daemon that stayed up this long resets the backoff.
const STABLE_MS = 30_000;
const HEALTH_TIMEOUT_MS = 10_000;
const HEALTH_POLL_MS = 200;
const STOP_KILL_MS = 5_000;

export interface DaemonOptions {
  binary: string;
  /** Loopback host:port the daemon listens on. */
  addr: string;
  onState: (state: DaemonState) => void;
  /** Receives the daemon's stdout and stderr; defaults to this process's own streams. */
  output?: NodeJS.WritableStream;
}

// readToken asks the binary for the local API token. The token leaves the process only
// through the return value: it is never written to disk or to logs.
export async function readToken(binary: string): Promise<string> {
  const { stdout } = await execFileAsync(binary, ['print-token'], { timeout: 5_000, maxBuffer: 4_096 });
  const token = stdout.trim();
  if (token === '') {
    throw new Error('print-token returned an empty token');
  }
  return token;
}

// Daemon runs the calango binary as a child process, waits until it answers /healthz,
// and restarts it with capped backoff when it exits.
export class Daemon {
  private child: ChildProcess | null = null;
  private connection: DaemonConnection | null = null;
  private state: DaemonState = { status: 'stopped' };
  private stopping = false;
  private backoffMs = BACKOFF_START_MS;
  private restartTimer: NodeJS.Timeout | null = null;
  private startedAt = 0;

  private readonly onProcessExit = (): void => {
    // Best effort only: an unexpected errno must never turn the final exit hook into a throw.
    try {
      signalGroup(this.child);
    } catch {
      // The process is going away; nothing useful to do with a failed signal.
    }
  };

  constructor(private readonly opts: DaemonOptions) {
    // POSIX has no parent-death signal. Make an owned daemon group self-terminate when
    // the Electron owner runs a normal exit path (e.g. an uncaught error in main) without
    // before-quit; a hard signal death bypasses this hook, so it is best-effort only.
    process.once('exit', this.onProcessExit);
  }

  getState(): DaemonState {
    return this.state;
  }

  connectionOrThrow(): DaemonConnection {
    if (this.connection === null) {
      throw new Error('daemon is not running');
    }
    return this.connection;
  }

  start(): Promise<void> {
    this.stopping = false;
    return this.launch();
  }

  async stop(): Promise<void> {
    this.stopping = true;
    if (this.restartTimer !== null) {
      clearTimeout(this.restartTimer);
      this.restartTimer = null;
    }
    const child = this.child;
    if (child === null) {
      this.setState({ status: 'stopped' });
      return;
    }
    const exited = Promise.withResolvers<void>();
    if (child.exitCode !== null || child.signalCode !== null) {
      exited.resolve();
    } else {
      // Graceful SIGTERM first; a daemon or descendant that ignores it must still die
      // when the stop deadline expires, otherwise "Quit" could hang forever. The deadline
      // also ends the wait: a child that was never observed alive must not block Quit.
      let deadline: NodeJS.Timeout | undefined;
      const finish = (): void => {
        clearTimeout(deadline);
        exited.resolve();
      };
      deadline = setTimeout(() => {
        signalGroup(child, 'SIGKILL');
        finish();
      }, STOP_KILL_MS);
      child.once('exit', finish);
      child.once('close', finish);
      child.once('error', finish);
      signalGroup(child);
    }
    await exited.promise;
    // The leader may have exited while descendants that ignore SIGTERM still hold its
    // stdio; the group id stays the leader's pid, so sweep what is left. A recycled pgid
    // is the residual risk this cannot rule out; the window is a single syscall.
    signalGroup(child, 'SIGKILL');
  }

  private async launch(): Promise<void> {
    this.setState({ status: 'starting' });
    let token: string;
    try {
      token = await readToken(this.opts.binary);
    } catch (err) {
      this.scheduleRestart(`token: ${err instanceof Error ? err.message : String(err)}`);
      return;
    }
    if (this.stopping) {
      return;
    }
    const baseUrl = `http://${this.opts.addr}`;

    // npm run prepends node_modules/.bin entries; they can shadow the user's authenticated CLI.
    const daemonPath = (process.env.PATH ?? '')
      .split(path.delimiter)
      .filter((entry) => !path.normalize(entry).toLowerCase().endsWith(`${path.sep}node_modules${path.sep}.bin`))
      .join(path.delimiter);
    const child = spawn(this.opts.binary, [], {
      env: { ...process.env, CALANGO_ADDR: this.opts.addr, PATH: daemonPath },
      // One owner for the daemon and everything it starts: a normal Stop terminates
      // the group, and an abrupt Electron exit gets one last SIGTERM in the exit hook.
      detached: process.platform !== 'win32',
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    this.child = child;
    child.stdout?.pipe(this.opts.output ?? process.stdout, { end: false });
    child.stderr?.pipe(this.opts.output ?? process.stderr, { end: false });

    let gone = false;
    const onGone = (reason: string): void => {
      if (gone) {
        return;
      }
      gone = true;
      if (this.child !== child) {
        return;
      }
      this.child = null;
      this.connection = null;
      this.scheduleRestart(reason);
    };
    child.once('error', (err) => onGone(`spawn: ${err.message}`));
    child.once('exit', (code, signal) => onGone(`exited (code ${code ?? 'none'}, signal ${signal ?? 'none'})`));

    const healthy = await waitHealthy(baseUrl, () => this.child === child);
    if (!healthy) {
      if (this.child === child) {
        signalGroup(child, 'SIGKILL');
      }
      return;
    }
    if (this.child !== child) {
      return;
    }
    this.connection = { baseUrl, token };
    this.startedAt = Date.now();
    this.setState({ status: 'running' });
  }

  private scheduleRestart(reason: string): void {
    if (this.stopping) {
      this.setState({ status: 'stopped' });
      return;
    }
    if (Date.now() - this.startedAt >= STABLE_MS) {
      this.backoffMs = BACKOFF_START_MS;
    }
    const wait = this.backoffMs;
    this.backoffMs = Math.min(this.backoffMs * 2, BACKOFF_CAP_MS);
    this.setState({ status: 'restarting', detail: `${reason}; retrying in ${wait} ms` });
    this.restartTimer = setTimeout(() => {
      this.restartTimer = null;
      void this.launch();
    }, wait);
  }

  private setState(state: DaemonState): void {
    this.state = state;
    this.opts.onState(state);
  }
}

// waitHealthy polls /healthz until it answers, the child stops being the current one,
// or the deadline passes.
async function waitHealthy(baseUrl: string, stillRunning: () => boolean): Promise<boolean> {
  const deadline = Date.now() + HEALTH_TIMEOUT_MS;
  while (stillRunning() && Date.now() < deadline) {
    try {
      const res = await fetch(`${baseUrl}/healthz`, { signal: AbortSignal.timeout(1_000) });
      if (res.ok) {
        return true;
      }
    } catch {
      // Not listening yet.
    }
    await delay(HEALTH_POLL_MS);
  }
  return false;
}

function delay(ms: number): Promise<void> {
  const { promise, resolve } = Promise.withResolvers<void>();
  setTimeout(resolve, ms);
  return promise;
}

// signalGroup signals the daemon's own POSIX process group; children that inherited its
// stdio die with it, so their handles cannot delay shutdown. The group id stays the
// leader's pid even after the leader is reaped, which is what lets the post-exit sweep
// reach a descendant that ignores SIGTERM. Windows lacks process groups here and
// child.kill terminates only the direct daemon. Signals are best-effort: a group that is
// already gone (or not ours anymore) must never abort the stop/exit path.
function signalGroup(child: ChildProcess | null, signal: NodeJS.Signals = 'SIGTERM'): void {
  const pid = child?.pid;
  if (child === null || pid === undefined) {
    return;
  }
  if (process.platform === 'win32') {
    if (child.exitCode === null && child.signalCode === null) child.kill(signal);
    return;
  }
  try {
    process.kill(-pid, signal);
  } catch (error) {
    const code = (error as NodeJS.ErrnoException).code;
    if (code !== 'ESRCH' && code !== 'EPERM') throw error;
  }
}
