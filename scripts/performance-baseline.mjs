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
//   - peak resident memory (RSS) of the daemon process.
//
// The daemon runs against a disposable data directory and a random vault key:
// no real data, no credentials, no network provider.
import { spawn, spawnSync } from 'node:child_process';
import { createHash, randomBytes } from 'node:crypto';
import { mkdtempSync, rmSync, statSync, writeFileSync, readFileSync, existsSync } from 'node:fs';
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

// rssKB returns the peak resident memory of a process in kibibytes.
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
  const ps = spawnSync('ps', ['-o', 'rss=', '-p', String(pid)], { encoding: 'utf8' });
  const value = Number(ps.stdout.trim());
  return Number.isFinite(value) ? value : null;
}

// buildBinary compiles the daemon with the same flags used by the release
// image. It keeps the binary in a temporary directory.
function buildBinary() {
  const dir = mkdtempSync(path.join(tmpdir(), 'calango-baseline-'));
  const bin = path.join(dir, 'calango');
  const res = spawnSync('go', ['build', '-trimpath', '-o', bin, './cmd/calango'], {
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
    const latencies = [];
    for (let i = 0; i < samples; i += 1) {
      const t0 = process.hrtime.bigint();
      const res = await fetch(healthz, { signal: AbortSignal.timeout(5000) });
      await res.arrayBuffer();
      if (res.status !== 200) throw new Error(`/healthz answered ${res.status}`);
      latencies.push(Number(process.hrtime.bigint() - t0) / 1e6);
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
        peakRssKb: rssKB(child.pid),
      },
    };
  } catch (err) {
    child.kill('SIGKILL');
    throw new Error(`${err.message}\n${stderr.slice(0, 2000)}`);
  } finally {
    child.kill('SIGTERM');
    rmSync(dataDir, { recursive: true, force: true });
    if (built) rmSync(built.dir, { recursive: true, force: true });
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
