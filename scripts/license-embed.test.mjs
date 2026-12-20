// Prova da chave pública de licença embutida na release (#75).
//
// Compila o daemon com scripts/build-daemon.mjs e chaves descartáveis geradas aqui, sobe o binário
// numa pasta temporária e consulta GET /v1/license. Nenhuma chave real entra no teste: os pares são
// criados por calango-devlicense em uma pasta temporária e apagados no fim. As chaves privadas
// nunca são impressas.
//
// Uso: node --test scripts/license-embed.test.mjs   (exige Go no PATH)
// CALANGO_LICENSE_TEST_DESKTOP=1 também verifica o payload Electron Linux x64 temporário.
// A chave descartável nunca permanece no caminho de empacotamento.
import assert from 'node:assert/strict';
import { execFile, spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdtemp, readFile, rm, stat, writeFile } from 'node:fs/promises';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { after, before, describe, it } from 'node:test';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import yaml from 'js-yaml';

const execFileAsync = promisify(execFile);
const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const EMBED_ENV = 'CALANGO_LICENSE_PUBLIC_KEY_EMBED';
const goos = { linux: 'linux', darwin: 'darwin', win32: 'windows' }[process.platform];
const goarch = { x64: 'amd64', arm64: 'arm64' }[process.arch];
const exe = goos === 'windows' ? '.exe' : '';

let work;
let devlicense;
const keys = {};

async function freePort() {
  const server = net.createServer();
  await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, '127.0.0.1', resolve);
  });
  const { port } = server.address();
  await new Promise((resolve) => server.close(resolve));
  return port;
}

async function newKeyPair(name) {
  const keyFile = path.join(work, `${name}.key`);
  const { stdout } = await execFileAsync(devlicense, ['keygen', '-out', keyFile]);
  const seed = (await readFile(keyFile, 'utf8')).trim();
  return { name, keyFile, pub: stdout.trim(), seed };
}

async function issueLicense(pair, file, days = 7) {
  const { stdout } = await execFileAsync(devlicense, [
    'issue',
    '-key',
    pair.keyFile,
    '-plan',
    'pro',
    '-days',
    String(days),
  ]);
  await writeFile(file, stdout);
}

// buildDaemon compila com build-daemon.mjs, como a esteira de release. Devolve o caminho do binário.
async function buildDaemon(name, embedValue) {
  const out = path.join(work, `calango-${name}${exe}`);
  const env = { ...process.env };
  delete env[EMBED_ENV];
  if (embedValue !== undefined) {
    env[EMBED_ENV] = embedValue;
  }
  await execFileAsync('node', ['scripts/build-daemon.mjs', '--goos', goos, '--goarch', goarch, '--out', out], {
    cwd: repoRoot,
    env,
    maxBuffer: 16 * 1024 * 1024,
  });
  return out;
}

// Usa o empacotador real, sem publicar nem instalar os artefatos com chave fixture.
async function buildDesktopPayload(daemon) {
  assert.equal(goos, 'linux', 'prova desktop somente em Linux');
  assert.equal(goarch, 'amd64', 'prova desktop somente em x64');
  const require = createRequire(import.meta.url);
  const desktopRoot = path.join(repoRoot, 'apps', 'desktop');
  const opts = { cwd: repoRoot, env: process.env, maxBuffer: 16 * 1024 * 1024 };
  for (const script of ['web:build', 'build:main', 'build:renderer']) {
    await execFileAsync('npm', ['run', script, ...(script === 'web:build' ? [] : ['-w', 'apps/desktop'])], opts);
  }
  const output = path.join(work, 'desktop');
  const config = path.join(work, 'electron-builder-license.json');
  // O daemon já foi compilado pelo script oficial dentro de work. Nem SIGKILL
  // pode deixá-lo na origem normal bin/linux-x64 usada pelos instaladores.
  const fixtureConfig = yaml.load(await readFile(path.join(desktopRoot, 'electron-builder.yml'), 'utf8'));
  fixtureConfig.extends = null;
  fixtureConfig.electronDist = path.dirname(require('electron'));
  fixtureConfig.directories.output = output;
  // O merge de extends concatena arrays; substituir no objeto completo evita
  // duas origens diferentes disputando resources/bin/calango.
  fixtureConfig.linux.extraResources = [{ from: daemon, to: 'bin/calango' }];
  await writeFile(config, JSON.stringify(fixtureConfig));
  await execFileAsync(
    process.execPath,
    [require.resolve('electron-builder/cli.js'), '--linux', '--x64', '--dir', '--publish', 'never', '--config', config],
    { ...opts, cwd: desktopRoot },
  );
  const resources = path.join(output, 'linux-unpacked', 'resources');
  await execFileAsync(
    process.execPath,
    ['scripts/verify-desktop-package.mjs', '--resources', resources, '--daemon', 'calango'],
    opts,
  );
  return path.join(resources, 'bin', 'calango');
}

// startDaemon sobe o binário com dados e chave do cofre descartáveis e devolve o estado da licença.
async function licenseStatusOf(binary, { licenseFile, envKey, dataDir, vaultKey, verify }) {
  dataDir ??= await mkdtemp(path.join(work, 'dados-'));
  vaultKey ??= randomBytes(32).toString('base64');
  const port = await freePort();
  const addr = `127.0.0.1:${port}`;
  const env = {
    ...(process.platform === 'win32' ? { SystemRoot: process.env.SystemRoot } : {}),
    HOME: dataDir,
    USERPROFILE: dataDir,
    APPDATA: path.join(dataDir, 'appdata'),
    LOCALAPPDATA: path.join(dataDir, 'localappdata'),
    XDG_CONFIG_HOME: path.join(dataDir, 'config'),
    XDG_DATA_HOME: path.join(dataDir, 'data'),
    XDG_CACHE_HOME: path.join(dataDir, 'cache'),
    PATH: path.join(dataDir, 'no-tools'),
    CALANGO_ADDR: addr,
    CALANGO_DATA_DIR: dataDir,
    CALANGO_VAULT_KEY: vaultKey,
    CALANGO_LICENSE_FILE: licenseFile,
  };
  delete env.CALANGO_LICENSE_PUBLIC_KEY;
  if (envKey) {
    env.CALANGO_LICENSE_PUBLIC_KEY = envKey;
  }
  const { stdout } = await execFileAsync(binary, ['print-token'], { env, timeout: 30_000 });
  const token = stdout.trim();
  let output = '';
  const child = spawn(binary, [], { env, stdio: ['ignore', 'pipe', 'pipe'] });
  child.stdout.on('data', (chunk) => {
    output += chunk;
  });
  child.stderr.on('data', (chunk) => {
    output += chunk;
  });
  try {
    const deadline = Date.now() + 30_000;
    for (;;) {
      assert.ok(Date.now() < deadline, `o daemon não respondeu a tempo:\n${output.slice(-1500)}`);
      assert.equal(child.exitCode, null, `o daemon encerrou:\n${output.slice(-1500)}`);
      try {
        const res = await fetch(`http://${addr}/healthz`, { signal: AbortSignal.timeout(1_000) });
        if (res.ok) {
          break;
        }
      } catch {
        // Ainda não está escutando.
      }
      await new Promise((resolve) => setTimeout(resolve, 150));
    }
    const res = await fetch(`http://${addr}/v1/license`, { headers: { Authorization: `Bearer ${token}` } });
    assert.equal(res.status, 200);
    const status = await res.json();
    if (verify) {
      await verify(async (route, options = {}) => {
        return fetch(`http://${addr}${route}`, {
          ...options,
          headers: { ...options.headers, Authorization: `Bearer ${token}` },
        });
      });
    }
    return { status, log: () => output };
  } finally {
    child.kill('SIGTERM');
    await new Promise((resolve) => {
      const timer = setTimeout(() => {
        child.kill('SIGKILL');
        resolve();
      }, 10_000);
      child.once('exit', () => {
        clearTimeout(timer);
        resolve();
      });
      if (child.exitCode !== null) {
        clearTimeout(timer);
        resolve();
      }
    });
  }
}

describe('chave pública de licença embutida (#75)', { timeout: 600_000 }, () => {
  let licenseA;
  let licenseB;
  let binaryA;
  let binaryDev;

  before(async () => {
    assert.ok(goos && goarch, `plataforma sem suporte: ${process.platform}/${process.arch}`);
    work = await mkdtemp(path.join(os.tmpdir(), 'calango-license-embed-'));
    devlicense = path.join(work, `devlicense${exe}`);
    await execFileAsync('go', ['build', '-o', devlicense, './cmd/calango-devlicense'], { cwd: repoRoot });
    keys.a = await newKeyPair('a');
    keys.b = await newKeyPair('b');
    licenseA = path.join(work, 'a.license');
    licenseB = path.join(work, 'b.license');
    await issueLicense(keys.a, licenseA);
    await issueLicense(keys.b, licenseB);
    binaryA = await buildDaemon('a', keys.a.pub);
    binaryDev = await buildDaemon('dev', undefined);
  });

  after(async () => {
    if (work) {
      await rm(work, { recursive: true, force: true });
    }
  });

  it('licença assinada pela chave embutida fica active; assinada por outra fica invalid/signature', async () => {
    const ok = await licenseStatusOf(binaryA, { licenseFile: licenseA });
    assert.equal(ok.status.state, 'active');
    assert.equal(ok.status.plan, 'pro');
    const bad = await licenseStatusOf(binaryA, { licenseFile: licenseB });
    assert.equal(bad.status.state, 'invalid');
    assert.equal(bad.status.reason, 'signature');
    assert.equal(bad.status.plan, 'free');
  });

  it('com chave embutida, CALANGO_LICENSE_PUBLIC_KEY é ignorada e o log avisa', async () => {
    const run = await licenseStatusOf(binaryA, { licenseFile: licenseB, envKey: keys.b.pub });
    assert.equal(run.status.state, 'invalid');
    assert.equal(run.status.reason, 'signature');
    assert.match(run.log(), /CALANGO_LICENSE_PUBLIC_KEY ignored/);
  });

  it('build de desenvolvimento, sem o parâmetro, usa CALANGO_LICENSE_PUBLIC_KEY e sem chave não valida nada', async () => {
    const withEnv = await licenseStatusOf(binaryDev, { licenseFile: licenseB, envKey: keys.b.pub });
    assert.equal(withEnv.status.state, 'active');
    assert.doesNotMatch(withEnv.log(), /CALANGO_LICENSE_PUBLIC_KEY ignored/);
    const none = await licenseStatusOf(binaryDev, { licenseFile: licenseA });
    assert.equal(none.status.state, 'invalid');
    assert.equal(none.status.reason, 'no_public_key');
  });

  it('variável vazia equivale a build de desenvolvimento', async () => {
    const binary = await buildDaemon('vazio', '');
    const run = await licenseStatusOf(binary, { licenseFile: licenseA, envKey: keys.a.pub });
    assert.equal(run.status.state, 'active');
  });

  const malformed = {
    'texto qualquer': 'nao-e-uma-chave',
    '31 bytes': Buffer.alloc(31, 7).toString('base64'),
    '33 bytes': Buffer.alloc(33, 7).toString('base64'),
    // Chave fixa cujo base64 tem '+' e '/', trocados pelo alfabeto url-safe; o '=' fica.
    base64url: () => Buffer.alloc(32, 0xfb).toString('base64').replaceAll('+', '-').replaceAll('/', '_'),
    // Mesmos 32 bytes, mas com o último caractere diferente do canônico: o decodificador estrito do Go recusa.
    'último caractere não canônico': () => {
      const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';
      const body = keys.a.pub.slice(0, 42);
      return `${body}${alphabet[alphabet.indexOf(keys.a.pub[42]) | 1]}=`;
    },
    'com espaço': () => ` ${keys.a.pub}`,
    'com quebra de linha': () => `${keys.a.pub}\n`,
  };
  for (const [name, value] of Object.entries(malformed)) {
    it(`chave malformada (${name}) interrompe o build e não deixa binário`, async () => {
      const raw = typeof value === 'function' ? value() : value;
      if (name === 'base64url') {
        assert.match(Buffer.alloc(32, 0xfb).toString('base64'), /[+/]/);
      }
      if (name === 'último caractere não canônico') {
        assert.notEqual(raw, keys.a.pub);
        assert.deepEqual(
          Buffer.from(raw, 'base64'),
          Buffer.from(keys.a.pub, 'base64'),
          'devia decodificar para os mesmos 32 bytes',
        );
      }
      const out = path.join(work, `calango-ruim-${name.replaceAll(' ', '-')}${exe}`);
      await assert.rejects(
        execFileAsync('node', ['scripts/build-daemon.mjs', '--goos', goos, '--goarch', goarch, '--out', out], {
          cwd: repoRoot,
          env: { ...process.env, [EMBED_ENV]: raw },
        }),
        (error) => {
          assert.notEqual(error.code, 0);
          assert.match(error.stderr, new RegExp(EMBED_ENV));
          return true;
        },
      );
      await assert.rejects(stat(out), { code: 'ENOENT' });
    });
  }

  async function verifyDowngrade(binary) {
    const current = path.join(work, 'transition.license');
    const dataDir = await mkdtemp(path.join(work, 'transition-data-'));
    const vaultKey = randomBytes(32).toString('base64');
    let memory;
    const assertMemory = async (request) => {
      const res = await request('/v1/memories?scope=account');
      assert.equal(res.status, 200);
      assert.ok((await res.json()).some((item) => item.id === memory.id && item.text === memory.text));
    };
    await issueLicense(keys.a, current, 7);
    const active = await licenseStatusOf(binary, {
      licenseFile: current,
      dataDir,
      vaultKey,
      verify: async (request) => {
        const created = await request('/v1/memories', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ scope: 'account', text: 'fixture de memória preservada' }),
        });
        assert.equal(created.status, 201);
        memory = await created.json();
        await assertMemory(request);
        await issueLicense(keys.a, current, -6);
        const graceRes = await request('/v1/license');
        assert.equal(graceRes.status, 200);
        const grace = await graceRes.json();
        assert.equal(grace.state, 'grace');
        assert.equal(grace.plan, 'pro');
        await issueLicense(keys.a, current, -8);
        const expiredRes = await request('/v1/license');
        assert.equal(expiredRes.status, 200);
        const expired = await expiredRes.json();
        assert.equal(expired.state, 'expired');
        assert.equal(expired.plan, 'free');
        await assertMemory(request);
      },
    });
    assert.equal(active.status.state, 'active');
    const reopened = await licenseStatusOf(binary, {
      licenseFile: current,
      dataDir,
      vaultKey,
      verify: assertMemory,
    });
    assert.equal(reopened.status.state, 'expired');
    assert.equal(reopened.status.plan, 'free');
  }

  it('tolerância e downgrade para Free preservam memória após reinício', async () => {
    await verifyDowngrade(binaryA);
  });

  it(
    'payload desktop Linux valida licença e preserva memória',
    {
      skip: process.env.CALANGO_LICENSE_TEST_DESKTOP !== '1',
    },
    async () => {
      const binary = await buildDesktopPayload(binaryA);
      const bytes = await readFile(binary);
      for (const pair of [keys.a, keys.b]) {
        assert.ok(!bytes.includes(Buffer.from(pair.seed)), 'semente privada no payload desktop');
      }
      const bad = await licenseStatusOf(binary, { licenseFile: licenseB, envKey: keys.b.pub });
      assert.equal(bad.status.state, 'invalid');
      assert.equal(bad.status.reason, 'signature');
      await verifyDowngrade(binary);
    },
  );

  it('nenhuma chave privada aparece no binário nem no log do daemon', async () => {
    const bytes = await readFile(binaryA);
    for (const pair of [keys.a, keys.b]) {
      assert.ok(!bytes.includes(Buffer.from(pair.seed)), `semente privada ${pair.name} encontrada no binário`);
    }
    assert.ok(bytes.includes(Buffer.from(keys.a.pub)), 'a chave pública embutida deveria estar no binário');
    const run = await licenseStatusOf(binaryA, { licenseFile: licenseA });
    for (const pair of [keys.a, keys.b]) {
      assert.ok(!run.log().includes(pair.seed), `semente privada ${pair.name} encontrada no log`);
    }
  });
});
