#!/usr/bin/env node
// Measures a reproducible performance baseline of the Calango daemon
// (issue #126). The script never invents numbers: every value it prints comes
// from the machine that ran it, and the environment is part of the output.
//
//   node scripts/performance-baseline.mjs                 # builds and measures
//   node scripts/performance-baseline.mjs --bin ./calango  # measures this binary
//   node scripts/performance-baseline.mjs --out baseline.json
//
// What it measures:
//   - binary size in bytes;
//   - cold start: from process spawn to the first successful /healthz;
//   - latency of a trivial endpoint (/healthz): p50 and p95 over N samples;
//   - latency of authenticated endpoints that read and write SQLite:
//     GET /v1/agents, POST /v1/conversations and GET .../messages;
//   - database size after those writes, and peak resident memory (RSS);
//   - CPU time consumed by the daemon process.
//
// The daemon runs against a disposable data directory and a random vault key:
// no real data, no credentials, no network provider. The scenarios stop at the
// API and the store: a model turn would need a provider, and a fabricated
// answer would be a number nobody can reproduce.
import { spawn, spawnSync } from 'node:child_process';
import { createHash, randomBytes } from 'node:crypto';
import { mkdtempSync, readdirSync, rmSync, statSync, writeFileSync, readFileSync, existsSync } from 'node:fs';
import { tmpdir, cpus } from 'node:os';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const args = process.argv.slice(2);
const option = (name, fallback) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
};
const flag = (name) => args.includes(`--${name}`);

const samples = Number(option('samples', '50'));
const coldStartTimeoutMs = Number(option('timeout', '30000'));
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const outFile = option('out', '');

// percentile returns the nearest-rank percentile of a sorted sample list.
function percentile(values, p) {
  if (values.length === 0) return null;
  const sorted = [...values].sort((a, b) => a - b);
  const rank = Math.ceil((p / 100) * sorted.length);
  return sorted[Math.min(sorted.length, Math.max(1, rank)) - 1];
}

// rssKB returns the peak resident memory of a process in kibibytes, or null
// when the platform does not expose it. Windows has neither /proc nor ps: the
// field is reported as null instead of failing the measurement.
function rssKB(pid) {
  if (process.platform === 'linux') {
    try {
      const status = readFileSync(`/proc/${pid}/status`, 'utf8');
      const match = status.match(/^VmHWM:\s+(\d+) kB$/m);
      if (match) return Number(match[1]);
    } catch {
      return null;
    }
    return null;
  }
  if (process.platform === 'win32') return null;
  const ps = spawnSync('ps', ['-o', 'rss=', '-p', String(pid)], { encoding: 'utf8' });
  if (ps.error || !ps.stdout) return null;
  const value = Number(ps.stdout.trim());
  return Number.isFinite(value) && value > 0 ? value : null;
}

// binaryName is the daemon file name of this platform. Windows requires the
// .exe suffix for the file to be executable.
function binaryName() {
  return process.platform === 'win32' ? 'calango.exe' : 'calango';
}

// cpuMillis returns the CPU time consumed by a process, or null when the
// platform does not expose it without a dependency.
function cpuMillis(pid) {
  if (process.platform === 'linux') {
    try {
      const stat = readFileSync(`/proc/${pid}/stat`, 'utf8');
      // Field 2 is the command name in parentheses and may contain spaces, so
      // the counters are read from the tail after the last ")".
      const tail = stat.slice(stat.lastIndexOf(')') + 2).split(' ');
      const ticks = Number(tail[11]) + Number(tail[12]); // utime + stime
      const hz = Number(spawnSync('getconf', ['CLK_TCK'], { encoding: 'utf8' }).stdout?.trim() || '100');
      if (!Number.isFinite(ticks) || !Number.isFinite(hz) || hz <= 0) return null;
      return Math.round((ticks * 1000) / hz);
    } catch {
      return null;
    }
  }
  if (process.platform === 'win32') return null;
  const ps = spawnSync('ps', ['-o', 'time=', '-p', String(pid)], { encoding: 'utf8' });
  const raw = ps.stdout?.trim() ?? '';
  if (ps.error || raw === '') return null;
  // ps prints [[dd-]hh:]mm:ss[.cc]; convert to milliseconds.
  const [days, rest] = raw.includes('-') ? raw.split('-') : ['0', raw];
  const parts = rest.split(':').map(Number);
  if (parts.some((n) => !Number.isFinite(n))) return null;
  const seconds = parts.reduce((total, part) => total * 60 + part, 0);
  return Math.round((Number(days) * 86400 + seconds) * 1000);
}

// dirSizeBytes sums the size of the regular files in a directory: the SQLite
// database plus any journal or WAL the daemon left behind.
function dirSizeBytes(dir) {
  let total = 0;
  for (const name of readdirSync(dir)) {
    try {
      const info = statSync(path.join(dir, name));
      if (info.isFile()) total += info.size;
    } catch {
      // A file that disappears between the listing and the stat is gone.
    }
  }
  return total;
}

// buildBinary compiles the daemon with the same flags used by the release
// image. It keeps the binary in a temporary directory.
function buildBinary() {
  const dir = mkdtempSync(path.join(tmpdir(), 'calango-baseline-'));
  const bin = path.join(dir, binaryName());
  const res = spawnSync('go', ['build', '-trimpath', '-buildvcs=false', '-o', bin, './cmd/calango'], {
    cwd: root,
    encoding: 'utf8',
    env: process.env,
  });
  if (res.status !== 0) {
    process.stderr.write(res.stderr || 'go build failed\n');
    process.exit(1);
  }
  return { bin, dir };
}

// waitHealthy waits until /healthz answers 200 and returns the elapsed time.
async function waitHealthy(url, timeoutMs, startedAt) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(url, { signal: AbortSignal.timeout(1000) });
      if (res.status === 200) {
        await res.arrayBuffer();
        return Date.now() - startedAt;
      }
      await res.arrayBuffer();
    } catch {
      // The daemon is not listening yet.
    }
    await new Promise((resolve) => setTimeout(resolve, 20));
  }
  throw new Error(`daemon did not answer /healthz within ${timeoutMs} ms`);
}

// waitExit resolves when the child exits or the timeout elapses.
function waitExit(child, timeoutMs) {
  if (child.exitCode !== null) return Promise.resolve();
  return new Promise((resolve) => {
    const timer = setTimeout(resolve, timeoutMs);
    child.once('exit', () => {
      clearTimeout(timer);
      resolve();
    });
  });
}

// removeBestEffort deletes a temporary directory. On Windows the daemon may
// still hold the SQLite file for a moment after it exits, and a locked file
// must not turn a successful measurement into a failure.
function removeBestEffort(dir) {
  try {
    rmSync(dir, { recursive: true, force: true });
  } catch {
    // The operating system will clean its own temporary directory.
  }
}

// apiCall performs one authenticated request and returns its latency in ms.
async function apiCall(base, token, method, pathname, body) {
  const t0 = process.hrtime.bigint();
  const res = await fetch(base + pathname, {
    method,
    headers: {
      Authorization: `Bearer ${token}`,
      ...(body === undefined ? {} : { 'content-type': 'application/json' }),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(15000),
  });
  const raw = await res.text();
  const ms = Number(process.hrtime.bigint() - t0) / 1e6;
  return { res, raw, ms };
}

// measureAPI exercises the authenticated paths that touch SQLite. Every number
// comes from the daemon in this run; nothing is fabricated. A model turn is not
// included: it would need a provider, and the benchmark never calls one.
async function measureAPI(addr, token, notes) {
  const base = `http://${addr}`;
  try {
    // One provider account is the smallest row that lets an agent exist. No
    // credential is stored: the account is only a target for the chain.
    const account = await apiCall(base, token, 'POST', '/v1/provider-accounts', { kind: 'anthropic', label: 'bench' });
    if (account.res.status !== 201 && account.res.status !== 200) {
      notes.push(`provider account answered ${account.res.status}: authenticated scenarios were skipped`);
      return null;
    }
    const accountID = JSON.parse(account.raw).id;

    const writeLatencies = [];
    const agentIDs = [];
    for (let i = 0; i < 10; i += 1) {
      const created = await apiCall(base, token, 'POST', '/v1/agents', {
        name: `bench-${i}`,
        token_limit_month: 100000,
        providers: [{ account_id: accountID, model: 'claude-bench' }],
      });
      if (created.res.status !== 201) {
        notes.push(`POST /v1/agents answered ${created.res.status}: write scenario stopped`);
        break;
      }
      writeLatencies.push(created.ms);
      agentIDs.push(JSON.parse(created.raw).id);
    }

    const listLatencies = [];
    for (let i = 0; i < samples; i += 1) {
      const listed = await apiCall(base, token, 'GET', '/v1/agents');
      if (listed.res.status !== 200) throw new Error(`GET /v1/agents answered ${listed.res.status}`);
      listLatencies.push(listed.ms);
    }

    const conversationLatencies = [];
    const conversationIDs = [];
    if (agentIDs.length > 0) {
      for (let i = 0; i < 10; i += 1) {
        const created = await apiCall(base, token, 'POST', '/v1/conversations', {
          agent_id: agentIDs[0],
          title: `bench conversation ${i}`,
        });
        if (created.res.status !== 201) {
          notes.push(`POST /v1/conversations answered ${created.res.status}: conversation scenario stopped`);
          break;
        }
        conversationLatencies.push(created.ms);
        conversationIDs.push(JSON.parse(created.raw).id);
      }
    }

    const messageLatencies = [];
    for (const id of conversationIDs) {
      const listed = await apiCall(base, token, 'GET', `/v1/conversations/${id}/messages`);
      if (listed.res.status !== 200) throw new Error(`GET messages answered ${listed.res.status}`);
      messageLatencies.push(listed.ms);
    }

    // Parallel tasks: concurrent reads over the same store, one wall-clock
    // window and the per-request latency distribution.
    const parallelStart = process.hrtime.bigint();
    const parallel = await Promise.all(
      Array.from({ length: Math.max(2, samples) }, () => apiCall(base, token, 'GET', '/v1/agents')),
    );
    const parallelElapsedMs = Number(process.hrtime.bigint() - parallelStart) / 1e6;
    for (const call of parallel) {
      if (call.res.status !== 200) throw new Error(`parallel GET /v1/agents answered ${call.res.status}`);
    }
    const parallelLatencies = parallel.map((call) => call.ms);

    // Reconnection: close the event socket and open it again, measuring the new
    // handshake. The endpoint is a WebSocket; the upgrade itself is the cost.
    const reconnectMs = await measureReconnect(base, token);

    const withPercentiles = (values, prefix) =>
      values.length === 0
        ? {}
        : {
            [`${prefix}Samples`]: values.length,
            [`${prefix}P50Ms`]: Number(percentile(values, 50).toFixed(3)),
            [`${prefix}P95Ms`]: Number(percentile(values, 95).toFixed(3)),
          };

    return {
      agentsCreated: agentIDs.length,
      conversationsCreated: conversationIDs.length,
      ...withPercentiles(writeLatencies, 'agentWrite'),
      ...withPercentiles(listLatencies, 'agentList'),
      ...withPercentiles(conversationLatencies, 'conversationWrite'),
      ...withPercentiles(messageLatencies, 'messageList'),
      parallelRequests: parallel.length,
      parallelElapsedMs: Number(parallelElapsedMs.toFixed(3)),
      ...withPercentiles(parallelLatencies, 'parallel'),
      reconnectMs,
    };
  } catch (err) {
    notes.push(`authenticated scenarios stopped: ${err.message}`);
    return null;
  }
}

// measureReconnect opens the event WebSocket, closes it and opens it again,
// returning the second handshake time in ms. A platform without WebSocket
// returns null instead of failing the measurement.
async function measureReconnect(base, token) {
  if (typeof WebSocket !== 'function') return null;
  const url = base.replace('http', 'ws') + '/v1/events';
  const openOnce = () =>
    new Promise((resolve, reject) => {
      const socket = new WebSocket(url, { headers: { Authorization: `Bearer ${token}` } });
      const timer = setTimeout(() => {
        try {
          socket.close();
        } catch {
          /* already closed */
        }
        reject(new Error('WebSocket handshake timed out'));
      }, 15000);
      socket.addEventListener('open', () => {
        clearTimeout(timer);
        try {
          socket.close();
        } catch {
          /* already closed */
        }
        resolve();
      });
      socket.addEventListener('error', () => {
        clearTimeout(timer);
        reject(new Error('WebSocket handshake failed'));
      });
    });
  try {
    await openOnce();
    const t0 = process.hrtime.bigint();
    await openOnce();
    return Number((Number(process.hrtime.bigint() - t0) / 1e6).toFixed(3));
  } catch {
    return null;
  }
}

async function main() {
  const provided = option('bin', '');
  const built = provided ? null : buildBinary();
  const bin = provided ? path.resolve(provided) : built.bin;
  if (!existsSync(bin)) {
    throw new Error(`binary not found: ${bin}`);
  }

  const dataDir = mkdtempSync(path.join(tmpdir(), 'calango-baseline-data-'));
  const port = 20000 + Math.floor(Math.random() * 30000);
  const addr = `127.0.0.1:${port}`;
  const healthz = `http://${addr}/healthz`;
  const env = {
    ...process.env,
    CALANGO_ADDR: addr,
    CALANGO_DATA_DIR: dataDir,
    CALANGO_VAULT_KEY: randomBytes(32).toString('base64'),
  };

  // print-token also creates the database with the same data directory, so the
  // token the benchmark uses is the one the daemon will accept.
  const tokenProcess = spawnSync(bin, ['print-token'], { env, encoding: 'utf8', timeout: 30000 });
  const token = tokenProcess.status === 0 ? tokenProcess.stdout.trim() : '';
  const apiNotes = [];
  if (token === '') {
    apiNotes.push('print-token failed: authenticated API scenarios were skipped');
  }

  const startedAt = Date.now();
  const child = spawn(bin, [], { env, stdio: ['ignore', 'pipe', 'pipe'] });
  let stderr = '';
  child.stderr.on('data', (chunk) => {
    stderr += chunk.toString();
  });
  child.stdout.resume();

  let report;
  try {
    const coldStartMs = await waitHealthy(healthz, coldStartTimeoutMs, startedAt);
    const cpuAtStart = cpuMillis(child.pid);
    const latencies = [];
    for (let i = 0; i < samples; i += 1) {
      const t0 = process.hrtime.bigint();
      const res = await fetch(healthz, { signal: AbortSignal.timeout(5000) });
      await res.arrayBuffer();
      if (res.status !== 200) throw new Error(`/healthz answered ${res.status}`);
      latencies.push(Number(process.hrtime.bigint() - t0) / 1e6);
    }

    const api = token === '' ? null : await measureAPI(addr, token, apiNotes);
    const peakRssKb = rssKB(child.pid);
    const cpuAtEnd = cpuMillis(child.pid);
    const notes = [...apiNotes];
    if (peakRssKb === null) {
      notes.push(`peak RSS is not exposed by ${process.platform}; peakRssKb is null`);
    }
    if (cpuAtStart === null || cpuAtEnd === null) {
      notes.push(`CPU time is not exposed by ${process.platform}; cpuMs is null`);
    }
    report = {
      tool: 'scripts/performance-baseline.mjs',
      measuredAt: new Date().toISOString(),
      environment: {
        platform: `${process.platform}-${process.arch}`,
        node: process.version,
        cpus: cpus().length,
        cpuModel: cpus()[0]?.model,
        go: spawnSync('go', ['version'], { encoding: 'utf8' }).stdout?.trim() || undefined,
        gitCommit: spawnSync('git', ['rev-parse', 'HEAD'], { cwd: root, encoding: 'utf8' }).stdout?.trim() || undefined,
      },
      binary: {
        path: bin,
        sizeBytes: statSync(bin).size,
        sha256: createHash('sha256').update(readFileSync(bin)).digest('hex'),
      },
      daemon: {
        addr,
        coldStartMs,
        healthzSamples: samples,
        healthzP50Ms: Number(percentile(latencies, 50).toFixed(3)),
        healthzP95Ms: Number(percentile(latencies, 95).toFixed(3)),
        peakRssKb,
        cpuMs: cpuAtStart === null || cpuAtEnd === null ? null : cpuAtEnd - cpuAtStart,
        dbSizeBytes: dirSizeBytes(dataDir),
        ...(api ?? {}),
      },
      ...(notes.length > 0 ? { notes } : {}),
    };
  } catch (err) {
    child.kill('SIGKILL');
    throw new Error(`${err.message}\n${stderr.slice(0, 2000)}`);
  } finally {
    child.kill('SIGTERM');
    await waitExit(child, 5000);
    removeBestEffort(dataDir);
    if (built) removeBestEffort(built.dir);
  }

  const json = JSON.stringify(report, null, 2);
  if (outFile) writeFileSync(path.resolve(outFile), `${json}\n`);
  process.stdout.write(`${json}\n`);
  if (flag('quiet')) process.exit(0);
}

main().catch((err) => {
  process.stderr.write(`${err.message}\n`);
  process.exit(1);
});
