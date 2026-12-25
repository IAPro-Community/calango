// Offline restore/rollback acceptance with two real Linux daemon binaries (#63).
// Run with Node >=22.12 and --experimental-sqlite. No provider or personal keyring is used.
import assert from 'node:assert/strict';
import { execFile, spawn } from 'node:child_process';
import { createHash, randomBytes } from 'node:crypto';
import { constants, createReadStream } from 'node:fs';
import { access, appendFile, mkdir, mkdtemp, readFile, rm, stat, writeFile } from 'node:fs/promises';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { setTimeout as delay } from 'node:timers/promises';
import { isDeepStrictEqual, parseArgs, promisify } from 'node:util';

const execFileAsync = promisify(execFile);
const { values } = parseArgs({
  options: {
    'previous-binary': { type: 'string' },
    'current-binary': { type: 'string' },
    summary: { type: 'string' },
  },
});
const results = [];
const secrets = [];
let fingerprints;

function redact(text) {
  let safe = String(text);
  for (const secret of secrets) if (secret) safe = safe.replaceAll(secret, '[redacted]');
  return safe;
}

function check(name, condition) {
  results.push({ name, ok: Boolean(condition) });
  console.log(`${condition ? 'ok' : 'FAIL'} ${name}`);
  assert.ok(condition, name);
}

async function fingerprint(file) {
  const hash = createHash('sha256');
  for await (const chunk of createReadStream(file)) hash.update(chunk);
  return hash.digest('hex');
}

async function freePort() {
  const server = net.createServer();
  await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, '127.0.0.1', resolve);
  });
  const { port } = server.address();
  await new Promise((resolve, reject) => server.close((error) => (error ? reject(error) : resolve())));
  return port;
}

function waitExit(child, timeoutMs) {
  if (child.exitCode !== null || child.signalCode !== null) {
    return Promise.resolve({ code: child.exitCode, signal: child.signalCode });
  }
  return new Promise((resolve) => {
    const done = (result) => {
      clearTimeout(timer);
      child.removeListener('exit', onExit);
      resolve(result);
    };
    const onExit = (code, signal) => done({ code, signal });
    const timer = setTimeout(() => done(null), timeoutMs);
    child.once('exit', onExit);
  });
}

function inspect(dataDir) {
  const db = new DatabaseSync(path.join(dataDir, 'calango.db'), { readOnly: true });
  try {
    assert.equal(db.prepare('PRAGMA integrity_check').get().integrity_check, 'ok');
    return {
      migrations: db.prepare('SELECT version, name, checksum FROM schema_migrations ORDER BY version').all(),
      vault: db.prepare('SELECT name, key_version, created_at, updated_at FROM vault_items ORDER BY name').all(),
    };
  } finally {
    db.close();
  }
}

// Rows of the owner's own tables. With columns, reads only those of an older schema, so an
// added table or column does not count as a difference.
const OWNER_TABLES = [
  'agents',
  'provider_accounts',
  'agent_providers',
  'conversations',
  'conversation_members',
  'messages',
  'runs',
  'tasks',
  'routines',
  'memories',
];

function ownerRows(dataDir, tables, columns) {
  const db = new DatabaseSync(path.join(dataDir, 'calango.db'), { readOnly: true });
  try {
    const read = {};
    for (const table of tables) {
      const names =
        columns?.[table] ??
        db
          .prepare(`PRAGMA table_info(${table})`)
          .all()
          .map((column) => column.name);
      assert.ok(names.length > 0, `table ${table} is missing`);
      const rows = db.prepare(`SELECT ${names.map((name) => `"${name}"`).join(', ')} FROM ${table}`).all();
      read[table] = { names, rows: rows.map((row) => JSON.stringify(row)).sort() };
    }
    return read;
  } finally {
    db.close();
  }
}

// Real records through the API. The message starts a run that fails without a provider:
// nothing leaves the machine. Returns the tables it filled: an older binary may not have the
// tasks route yet, and only that absence is accepted.
async function seedOwnerData(request) {
  const post = async (route, body) => {
    const response = await request('POST', route, body);
    assert.ok(
      [201, 202].includes(response.status),
      `POST ${route} answered ${response.status}: ${JSON.stringify(response.body)}`,
    );
    return response.body;
  };
  const account = await post('/v1/provider-accounts', { kind: 'codex', label: 'trabalho' });
  const agent = await post('/v1/agents', {
    name: 'Ágata',
    role: 'organização',
    instructions: 'Texto do dono com acentuação: ação, água.',
    providers: [{ account_id: account.id, model: 'modelo-sintetico' }],
    token_limit_month: 1000,
  });
  const conversation = await post('/v1/conversations', { agent_id: agent.id, title: 'Plano de ação' });
  const sent = await post(`/v1/conversations/${conversation.id}/messages`, { body: 'mensagem antes da atualização' });
  const hasTasks = (await request('GET', '/v1/tasks')).status !== 404;
  if (hasTasks) {
    await post('/v1/tasks', { title: 'Revisar contrato', description: 'antes da atualização', agent_id: agent.id });
  }
  await post('/v1/memories', { scope: 'agent', scope_id: agent.id, kind: 'preference', text: 'Prefere manhã' });
  const routine = await post('/v1/routines', {
    agent_id: agent.id,
    name: 'Resumo semanal',
    prompt: 'Resuma a semana.',
    trigger_kind: 'cron',
    schedule: '0 9 1 1 *',
  });
  assert.ok(routine.id);
  const deadline = Date.now() + 15_000;
  for (;;) {
    const run = await request('GET', `/v1/runs/${sent.run.id}`);
    if (['done', 'failed', 'stopped'].includes(run.body?.status)) break;
    assert.ok(Date.now() < deadline, 'The seeded run did not finish.');
    await delay(100);
  }
  return OWNER_TABLES.filter((table) => table !== 'tasks' || hasTasks);
}

async function main() {
  assert.equal(process.platform, 'linux', 'This acceptance script targets Linux; it does not certify other platforms.');
  assert.ok(
    values['previous-binary'] && values['current-binary'],
    'Both --previous-binary and --current-binary are required.',
  );
  const previous = path.resolve(values['previous-binary']);
  const current = path.resolve(values['current-binary']);
  await Promise.all([access(previous, constants.X_OK), access(current, constants.X_OK)]);
  fingerprints = { previous: await fingerprint(previous), current: await fingerprint(current) };
  check('the two supplied binaries have different bytes', fingerprints.previous !== fingerprints.current);

  const work = await mkdtemp(path.join(os.tmpdir(), 'calango-backup-ç-'));
  let active = null;
  let output = '';
  try {
    for (const dir of ['home', 'config', 'xdg-data', 'cache', 'tmp', 'keys', 'no-executables']) {
      await mkdir(path.join(work, dir), { mode: 0o700 });
    }
    const key1 = randomBytes(32).toString('base64');
    const key2 = randomBytes(32).toString('base64');
    const wrongKey = randomBytes(32).toString('base64');
    secrets.push(key1, key2, wrongKey);
    const keyFile = path.join(work, 'keys', 'v1');
    const nextKeyFile = path.join(work, 'keys', 'v2');
    const wrongKeyFile = path.join(work, 'keys', 'wrong');
    await Promise.all(
      [
        [keyFile, key1],
        [nextKeyFile, key2],
        [wrongKeyFile, wrongKey],
      ].map(([file, key]) => writeFile(file, `${key}\n`, { mode: 0o600 })),
    );
    const environment = (dataDir, port, key = keyFile, version = 1, previousKey) => ({
      // Absolute daemon paths still work; CLI/npm discovery cannot reach outside the lab.
      PATH: path.join(work, 'no-executables'),
      HOME: path.join(work, 'home'),
      XDG_CONFIG_HOME: path.join(work, 'config'),
      XDG_DATA_HOME: path.join(work, 'xdg-data'),
      XDG_CACHE_HOME: path.join(work, 'cache'),
      TMPDIR: path.join(work, 'tmp'),
      LANG: 'C.UTF-8',
      CALANGO_DATA_DIR: dataDir,
      CALANGO_ADDR: `127.0.0.1:${port}`,
      CALANGO_VAULT_KEY_FILE: key,
      CALANGO_VAULT_KEY_VERSION: String(version),
      ...(previousKey ? { CALANGO_VAULT_KEY_PREVIOUS_FILE: previousKey } : {}),
    });
    const stop = async () => {
      const child = active;
      if (!child) return;
      if (child.exitCode === null && child.signalCode === null) child.kill('SIGTERM');
      const result = await waitExit(child, 10_000);
      if (!result) {
        child.kill('SIGKILL');
        await waitExit(child, 5_000);
        throw new Error('Daemon did not stop gracefully; snapshot refused.');
      }
      active = null;
      assert.equal(result.code, 0, 'Daemon must exit cleanly before an offline snapshot.');
    };
    const start = async (binary, dataDir, key, version, previousKey) => {
      assert.equal(active, null);
      const port = await freePort();
      const env = environment(dataDir, port, key, version, previousKey);
      active = spawn(binary, [], { cwd: work, env, stdio: ['ignore', 'pipe', 'pipe'] });
      const child = active;
      let launchError;
      child.once('error', (error) => {
        launchError = error;
      });
      for (const stream of [child.stdout, child.stderr])
        stream.on('data', (chunk) => {
          output += chunk.toString();
        });
      const baseUrl = `http://127.0.0.1:${port}`;
      const deadline = Date.now() + 30_000;
      let ready = false;
      while (Date.now() < deadline) {
        if (launchError) throw launchError;
        if (child.exitCode !== null || child.signalCode !== null) throw new Error('Daemon exited before readiness.');
        try {
          const response = await fetch(`${baseUrl}/healthz`, { signal: AbortSignal.timeout(1_000) });
          await response.arrayBuffer();
          if (response.status === 200) {
            ready = true;
            break;
          }
        } catch {
          // Only wait for startup; no model request or test failure is retried.
        }
        await delay(100);
      }
      assert.ok(ready, 'Daemon readiness deadline exceeded.');
      const { stdout } = await execFileAsync(binary, ['print-token'], { cwd: work, env, timeout: 10_000 });
      const token = stdout.trim();
      assert.ok(token, 'print-token returned no local token.');
      secrets.push(token);
      let operations = 0;
      const request = async (method, route, body, authenticated = true) => {
        const response = await fetch(`${baseUrl}${route}`, {
          method,
          headers: {
            ...(authenticated ? { Authorization: `Bearer ${token}` } : {}),
            'Content-Type': 'application/json',
            ...(method === 'POST' ? { 'Idempotency-Key': `backup-${++operations}` } : {}),
          },
          body: body === undefined ? undefined : JSON.stringify(body),
          signal: AbortSignal.timeout(5_000),
        });
        const text = await response.text();
        // A route the binary does not have answers in plain text.
        const json = response.headers.get('content-type')?.includes('json');
        return { status: response.status, body: text && json ? JSON.parse(text) : text || null };
      };
      return { token, request };
    };
    const original = path.join(work, 'original data');
    const before = await start(previous, original);
    const sentinel = { value: 'synthetic-value-for-backup-only' };
    secrets.push(sentinel.value);
    const set = await before.request('PUT', '/v1/vault/backup-checkpoint', sentinel);
    assert.equal(set.status, 200);
    const originalMetadata = set.body;
    const tables = await seedOwnerData(before.request);
    console.log(`owner tables compared: ${tables.join(', ')}`);
    const originalToken = before.token;
    const extraFile = 'offline directory payload — synthetic';
    await mkdir(path.join(original, 'workspace'), { recursive: true, mode: 0o700 });
    await writeFile(path.join(original, 'workspace', 'checkpoint.txt'), extraFile, { mode: 0o600 });
    await stop();
    for (const suffix of ['-wal', '-shm', '-journal']) {
      const sidecar = await stat(path.join(original, `calango.db${suffix}`)).catch((error) => {
        if (error.code === 'ENOENT') return null;
        throw error;
      });
      assert.equal(sidecar, null, 'An offline snapshot requires closed SQLite files.');
    }
    const archive = path.join(work, 'pre-update.tar');
    await execFileAsync('tar', ['-C', original, '-cf', archive, '.'], { cwd: work, timeout: 30_000 });
    await execFileAsync('tar', ['-tf', archive], { cwd: work, timeout: 10_000 });
    const oldState = inspect(original);
    const oldRows = ownerRows(original, tables);
    const oldColumns = Object.fromEntries(Object.entries(oldRows).map(([table, { names }]) => [table, names]));
    check(
      'the snapshot has owner data in every compared table',
      Object.values(oldRows).every(({ rows }) => rows.length > 0),
    );
    check(
      'previous binary creates the real schema and encrypted API token',
      oldState.vault.some((item) => item.name === 'api-token'),
    );
    const snapshotHash = await fingerprint(archive);
    const archiveBytes = await readFile(archive);
    check(
      'offline archive contains neither plaintext keys nor fixture secrets',
      secrets.every((secret) => !archiveBytes.includes(Buffer.from(secret))),
    );
    const restore = async (name) => {
      const target = path.join(work, name);
      await mkdir(target, { mode: 0o700 });
      await execFileAsync('tar', ['-C', target, '-xf', archive], { cwd: work, timeout: 30_000 });
      return target;
    };
    const verify = async (label, running, dataDir) => {
      check(`${label}: vault decrypts the exact pre-backup local token`, running.token === originalToken);
      const listed = await running.request('GET', '/v1/vault');
      assert.equal(listed.status, 200);
      check(
        `${label}: vault metadata survives`,
        isDeepStrictEqual(
          listed.body.find((item) => item.name === 'backup-checkpoint'),
          originalMetadata,
        ),
      );
      check(
        `${label}: non-database file survives`,
        (await readFile(path.join(dataDir, 'workspace', 'checkpoint.txt'), 'utf8')) === extraFile,
      );
      const unauthorized = await running.request('GET', '/v1/vault', undefined, false);
      check(`${label}: unauthenticated API stays denied`, unauthorized.status === 401);
    };
    const upgradedDir = await restore('restored current');
    await verify('current restore', await start(current, upgradedDir), upgradedDir);
    await stop();
    const upgradedState = inspect(upgradedDir);
    check(
      'current binary applies a real pending schema version',
      upgradedState.migrations.at(-1).version > oldState.migrations.at(-1).version,
    );
    check(
      'existing migration identities remain unchanged',
      isDeepStrictEqual(upgradedState.migrations.slice(0, oldState.migrations.length), oldState.migrations),
    );
    check(
      'owner data is identical after the schema upgrade',
      isDeepStrictEqual(ownerRows(upgradedDir, tables, oldColumns), oldRows),
    );
    await verify('key rotation', await start(current, upgradedDir, nextKeyFile, 2, keyFile), upgradedDir);
    await stop();
    check(
      'startup rewraps all stored items under the new key version',
      inspect(upgradedDir).vault.every((item) => item.key_version === 2),
    );
    await verify('current key only', await start(current, upgradedDir, nextKeyFile, 2), upgradedDir);
    await stop();
    let wrongKeyRefused = false;
    try {
      await execFileAsync(current, [], {
        cwd: work,
        env: environment(upgradedDir, await freePort(), wrongKeyFile, 2),
        timeout: 5_000,
      });
    } catch (error) {
      output += `${error.stdout ?? ''}${error.stderr ?? ''}`;
      wrongKeyRefused = Number.isInteger(error.code) && error.code !== 0 && !error.killed && !error.signal;
    }
    check('wrong key is rejected by process failure, not a timeout', wrongKeyRefused);
    await verify('after wrong key refusal', await start(current, upgradedDir, nextKeyFile, 2), upgradedDir);
    await stop();
    const rollbackDir = await restore('rollback previous');
    await verify('previous rollback', await start(previous, rollbackDir), rollbackDir);
    await stop();
    check(
      'rollback restores the pre-update schema before running the previous binary',
      isDeepStrictEqual(inspect(rollbackDir).migrations, oldState.migrations),
    );
    check('owner data is identical after the rollback', isDeepStrictEqual(ownerRows(rollbackDir, tables), oldRows));
    check('original pre-update archive remains byte-identical', (await fingerprint(archive)) === snapshotHash);
    check(
      'daemon logs contain none of the disposable secrets',
      secrets.every((secret) => !output.includes(secret)),
    );
    console.log(
      `schema: ${oldState.migrations.length} -> ${upgradedState.migrations.length} -> ${oldState.migrations.length}`,
    );
  } catch (error) {
    if (output) console.error(redact(output));
    throw error;
  } finally {
    if (active && active.exitCode === null && active.signalCode === null) {
      active.kill('SIGTERM');
      if (!(await waitExit(active, 10_000))) {
        active.kill('SIGKILL');
        await waitExit(active, 5_000);
      }
    }
    await rm(work, { recursive: true, force: true });
  }
}

try {
  await main();
} catch (error) {
  results.push({ name: 'acceptance run', ok: false });
  console.error(redact(error.message));
  process.exitCode = 1;
} finally {
  if (values.summary) {
    const lines = [
      '### Offline backup: previous/current Linux binaries (#63)',
      '',
      ...(fingerprints
        ? [`Previous SHA256: ${fingerprints.previous}`, `Current SHA256: ${fingerprints.current}`, '']
        : []),
      '| Verification | Result |',
      '|---|---|',
      ...results.map((result) => `| ${result.name} | ${result.ok ? 'PASS' : 'FAIL'} |`),
      '',
      'Synthetic explicit key files only. Native keyring recovery and released/signed artifact acceptance are not certified by this run.',
      '',
    ];
    await appendFile(path.resolve(values.summary), `${lines.join('\n')}\n`);
  }
}
