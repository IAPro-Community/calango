import { spawnSync } from 'node:child_process';
import { closeSync, constants, fstatSync, lstatSync, mkdirSync, openSync, readFileSync } from 'node:fs';
import { createServer } from 'node:net';
import path from 'node:path';

// Isolate the test daemon from Vite/Xvfb and the kernel's automatic TCP allocation.
const firstPort = 30_000;
const lastPort = 30_063;

function canBind(port: number): Promise<boolean> {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.once('error', (error: NodeJS.ErrnoException) => {
      if (error.code === 'EADDRINUSE') resolve(false);
      else reject(new Error('Could not probe the dedicated loopback TCP port'));
    });
    server.listen(port, '127.0.0.1', () => {
      server.close((error) => (error ? reject(new Error('Could not close the dedicated TCP probe')) : resolve(true)));
    });
  });
}

export async function leaseDaemonPort(
  scope = `/tmp/calango-desktop-e2e-ports-${process.getuid?.()}`,
  ephemeral = readFileSync('/proc/sys/net/ipv4/ip_local_port_range', 'utf8').trim(),
  probe = canBind,
): Promise<{ port: number; release: () => void }> {
  const bounds = ephemeral.match(/^(\d+)\s+(\d+)$/);
  if (!bounds) throw new Error('Invalid Linux ephemeral TCP port range');
  const low = Number(bounds[1]);
  const high = Number(bounds[2]);
  if (low < 1 || high > 65_535 || low > high) throw new Error('Invalid Linux ephemeral TCP port range');

  try {
    mkdirSync(scope, { mode: 0o700 });
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code !== 'EEXIST') throw error;
  }
  const stat = lstatSync(scope);
  if (!stat.isDirectory() || stat.uid !== process.getuid?.() || (stat.mode & 0o077) !== 0) {
    throw new Error('Unsafe Calango E2E TCP lease directory');
  }

  // flock follows the open file description inherited as fd 3. Keep the
  // parent's fd through teardown and never unlink its lock inode.
  // Programs ignoring this protocol can still bind after the probe.
  for (let port = firstPort; port <= lastPort; port++) {
    if (port >= low && port <= high) continue;
    const fd = openSync(
      path.join(scope, String(port)),
      constants.O_CREAT | constants.O_RDWR | constants.O_NOFOLLOW,
      0o600,
    );
    let available = false;
    try {
      const lock = fstatSync(fd);
      if (!lock.isFile() || lock.uid !== process.getuid?.() || (lock.mode & 0o077) !== 0 || lock.nlink !== 1) {
        throw new Error('Unsafe Calango E2E TCP lease file');
      }
      const result = spawnSync('flock', ['-n', '-E', '73', '3'], { stdio: ['ignore', 'ignore', 'ignore', fd] });
      if (result.error) throw new Error('Calango desktop E2E requires flock', { cause: result.error });
      if (result.status === 73) continue;
      if (result.status !== 0) throw new Error('Could not lock Calango E2E TCP port');
      available = await probe(port);
      if (available) return { port, release: () => closeSync(fd) };
    } finally {
      if (!available) closeSync(fd);
    }
  }
  throw new Error(`No dedicated loopback TCP port available for Calango E2E (${firstPort}–${lastPort})`);
}
