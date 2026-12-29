// Ensaio técnico de TLS e isolamento do piloto Web (#204, gate #188): dois nós, um por
// participante, atrás de um Caddy real com a mesma diretiva de proxy do deploy.
// Uso: node scripts/gate-web-tls.mjs --binary <calango> [--summary arquivo.md]
// Requer Linux e Docker. O binário precisa ter o cliente Web embutido (npm run web:build
// antes do go build). Não usa provider, conta nem keyring; tudo é descartável.
// Não substitui o nó de referência, o certificado público nem o aceite humano.
import assert from 'node:assert/strict';
import { execFile, spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { appendFile, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import http from 'node:http';
import https from 'node:https';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import tls from 'node:tls';
import { parseArgs, promisify } from 'node:util';
import { isUntrustedCA, logsContainNoSecrets } from './gate-web-tls-checks.mjs';

const run = promisify(execFile);
const { values } = parseArgs({ options: { binary: { type: 'string' }, summary: { type: 'string' } } });
const CADDY = 'caddy:2.10@sha256:c3d7ee5d2b11f9dc54f947f68a734c84e9c9666c92c88a7f30b9cba5da182adb';
const results = [];
const secrets = [];
let logs = '';

function check(name, ok) {
  results.push({ name, ok: Boolean(ok) });
  console.log(`${ok ? 'ok' : 'FALHOU'} ${name}`);
}

async function freePort() {
  const server = net.createServer();
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address();
  await new Promise((resolve) => server.close(resolve));
  return port;
}

async function until(what, probe) {
  const deadline = Date.now() + 30_000;
  for (;;) {
    const value = await probe().catch(() => undefined);
    if (value) return value;
    assert.ok(Date.now() < deadline, `prazo esgotado: ${what}`);
    await delay(150);
  }
}

// request sempre conecta em 127.0.0.1; o nome do participante vai no Host e no SNI, e o
// certificado é conferido contra a CA do Caddy deste ensaio.
function request(base, method, route, { headers = {}, body, ca } = {}) {
  const url = new URL(route, base);
  const secure = url.protocol === 'https:';
  return new Promise((resolve, reject) => {
    const req = (secure ? https : http).request(
      {
        host: '127.0.0.1',
        port: url.port,
        servername: url.hostname,
        method,
        path: url.pathname,
        ca,
        agent: false,
        timeout: 5_000,
        headers: {
          Host: url.host,
          ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
          ...headers,
        },
      },
      (res) => {
        let text = '';
        res.on('data', (chunk) => {
          text += chunk;
        });
        res.on('end', () => {
          let json = null;
          try {
            json = JSON.parse(text);
          } catch {
            // Resposta sem JSON: HTML do cliente ou corpo vazio.
          }
          resolve({ status: res.statusCode, headers: res.headers, text, json });
        });
      },
    );
    req.on('timeout', () => req.destroy(new Error('timeout')));
    req.on('error', reject);
    req.end(body === undefined ? undefined : JSON.stringify(body));
  });
}

function websocketStatus(base, cookie, ca) {
  const url = new URL(base);
  return new Promise((resolve, reject) => {
    const socket = tls.connect({ host: '127.0.0.1', port: url.port, servername: url.hostname, ca }, () => {
      socket.write(
        `GET /v1/events HTTP/1.1\r\nHost: ${url.host}\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n` +
          `Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: ${randomBytes(16).toString('base64')}\r\n` +
          `Origin: ${url.origin}\r\nCookie: ${cookie}\r\n\r\n`,
      );
    });
    socket.setTimeout(5_000, () => socket.destroy(new Error('timeout')));
    socket.once('error', reject);
    socket.once('data', (chunk) => {
      resolve(Number(chunk.toString().split(' ')[1]));
      socket.destroy();
    });
  });
}

async function main() {
  assert.equal(process.platform, 'linux', 'Este ensaio roda em Linux.');
  assert.ok(values.binary, 'Informe --binary.');
  const binary = path.resolve(values.binary);
  const work = await mkdtemp(path.join(os.tmpdir(), 'calango-tls-'));
  const container = `calango-gate-tls-${randomBytes(4).toString('hex')}`;
  const children = [];
  try {
    const startNode = async (node) => {
      const child = spawn(binary, [], { cwd: node.dir, env: node.env, stdio: ['ignore', 'pipe', 'pipe'] });
      children.push(child);
      node.child = child;
      for (const stream of [child.stdout, child.stderr])
        stream.on('data', (chunk) => {
          logs += chunk;
        });
      await until(`daemon ${node.name}`, async () => (await request(node.direct, 'GET', '/healthz')).status === 200);
    };
    const nodes = [];
    for (const name of ['participante-a', 'participante-b']) {
      const dir = path.join(work, name);
      await mkdir(path.join(dir, 'vazio'), { recursive: true, mode: 0o700 });
      const key = randomBytes(32).toString('base64');
      secrets.push(key);
      await writeFile(path.join(dir, 'vault.key'), `${key}\n`, { mode: 0o600 });
      const port = await freePort();
      const node = { name, dir, port, direct: `http://127.0.0.1:${port}`, tlsPort: await freePort() };
      node.https = `https://${name}.localhost:${node.tlsPort}`;
      node.env = {
        PATH: path.join(dir, 'vazio'),
        HOME: dir,
        LANG: 'C.UTF-8',
        CALANGO_DATA_DIR: path.join(dir, 'dados'),
        CALANGO_ADDR: `127.0.0.1:${port}`,
        CALANGO_VAULT_KEY_FILE: path.join(dir, 'vault.key'),
        CALANGO_TRUSTED_PROXIES: '127.0.0.1/32',
        CALANGO_WEB: '1',
      };
      await startNode(node);
      node.token = (await run(binary, ['print-token'], { cwd: dir, env: node.env })).stdout.trim();
      secrets.push(node.token);
      nodes.push(node);
    }

    const caddyfile = path.join(work, 'Caddyfile');
    await writeFile(
      caddyfile,
      `{\n\tadmin off\n\tauto_https disable_redirects\n}\n${nodes
        .map((n) => `${n.https} {\n\tbind 127.0.0.1\n\ttls internal\n\treverse_proxy 127.0.0.1:${n.port}\n}\n`)
        .join('')}`,
    );
    await run('docker', [
      'run',
      '-d',
      '--rm',
      '--name',
      container,
      '--network',
      'host',
      '-v',
      `${caddyfile}:/etc/caddy/Caddyfile:ro`,
      CADDY,
    ]);
    const ca = await until('CA do Caddy', async () => {
      const { stdout } = await run('docker', ['exec', container, 'cat', '/data/caddy/pki/authorities/local/root.crt']);
      return stdout.includes('BEGIN CERTIFICATE') && stdout;
    });
    for (const n of nodes)
      await until(`TLS de ${n.name}`, async () => (await request(n.https, 'GET', '/healthz', { ca })).status === 200);
    check('certificado válido para o nome de cada participante, conferido contra a CA', true);
    const untrusted = await request(nodes[0].https, 'GET', '/healthz').catch((error) => error);
    check('sem confiar na CA a conexão é recusada', isUntrustedCA(untrusted));

    const pairingCode = async (n) => {
      const made = await request(n.direct, 'POST', '/v1/pairing-codes', {
        headers: { Authorization: `Bearer ${n.token}` },
        body: {},
      });
      assert.equal(made.status, 201, 'código de pareamento');
      secrets.push(made.json.code);
      return made.json.code;
    };
    const login = (n, code, headers = {}) =>
      request(n.https, 'POST', '/v1/web/session', {
        ca,
        headers: { Origin: new URL(n.https).origin, ...headers },
        body: { pairing_code: code, device_name: 'Navegador do ensaio' },
      });
    const [a, b] = nodes;

    const page = await request(a.https, 'GET', '/web/', { ca });
    check('o cliente Web abre por HTTPS', page.status === 200 && page.text.includes('<html'));
    const csp = page.headers['content-security-policy'] ?? '';
    check(
      'CSP só com a própria origem, sem script inline nem moldura',
      csp.includes("script-src 'self';") && csp.includes("frame-ancestors 'none'") && !csp.includes('*'),
    );
    const themeBoot = await request(a.https, 'GET', '/web/theme-boot.js', { ca });
    check(
      'theme-boot.js chega como JavaScript pelo proxy',
      themeBoot.status === 200 && (themeBoot.headers['content-type'] ?? '').includes('javascript'),
    );

    const code = await pairingCode(a);
    const plain = await request(a.direct, 'POST', '/v1/web/session', {
      headers: { Host: 'participante-a.localhost', Origin: 'http://participante-a.localhost' },
      body: { pairing_code: code, device_name: 'x' },
    });
    check('login remoto em HTTP é recusado sem gastar o código', plain.status === 403);
    const cross = await login(a, code, { Origin: 'https://outro.example' });
    check('login vindo de outra origem é recusado', cross.status === 403);
    const wrongNode = await login(b, code);
    check('o código do participante A não entra no nó do participante B', wrongNode.status >= 400);

    const open = async (n, c) => {
      const answer = await login(n, c);
      assert.equal(answer.status, 201, `login em ${n.name}`);
      const cookieLine = answer.headers['set-cookie']?.[0] ?? '';
      const session = {
        line: cookieLine,
        cookie: cookieLine.split(';')[0],
        csrf: answer.json.csrf_token,
        text: answer.text,
      };
      secrets.push(session.cookie.split('=')[1], session.csrf);
      return session;
    };
    const sa = await open(a, code);
    const sb = await open(b, await pairingCode(b));
    check(
      'cookie Secure, HttpOnly e SameSite=Strict',
      /; Secure/i.test(sa.line) && /; HttpOnly/i.test(sa.line) && /; SameSite=Strict/i.test(sa.line),
    );
    check(
      'a resposta do login não traz o token do nó nem o cookie',
      !sa.text.includes(a.token) && !sa.text.includes(sa.cookie.split('=')[1]),
    );
    check('o mesmo código não entra duas vezes', (await login(a, code)).status >= 400);

    const get = (n, s, route) => request(n.https, 'GET', route, { ca, headers: { Cookie: s.cookie } });
    check(
      'cada sessão lê o próprio nó',
      (await get(a, sa, '/v1/agents')).status === 200 && (await get(b, sb, '/v1/agents')).status === 200,
    );
    check(
      'a sessão de um participante não vale no nó do outro',
      (await get(b, sa, '/v1/agents')).status === 401 && (await get(a, sb, '/v1/agents')).status === 401,
    );
    check('sem sessão a API responde 401', (await request(a.https, 'GET', '/v1/agents', { ca })).status === 401);
    const denied = [];
    for (const [method, route] of [
      ['GET', '/v1/vault'],
      ['GET', '/v1/devices'],
      ['GET', '/v1/audit/export'],
    ])
      denied.push((await request(a.https, method, route, { ca, headers: { Cookie: sa.cookie } })).status);
    for (const route of ['/v1/pairing-codes', '/v1/auth/rotate-token', '/v1/agents'])
      denied.push(
        (
          await request(a.https, 'POST', route, {
            ca,
            body: {},
            headers: { Cookie: sa.cookie, 'X-CSRF-Token': sa.csrf, Origin: new URL(a.https).origin },
          })
        ).status,
      );
    check(
      'rotas de privilégio negam a sessão do navegador (403)',
      denied.every((status) => status === 403),
    );
    const write = (headers) =>
      request(a.https, 'DELETE', '/v1/web/session', {
        ca,
        headers: { Cookie: sa.cookie, Origin: new URL(a.https).origin, ...headers },
      });
    check('escrita sem o token CSRF é recusada', (await write({})).status === 403);
    check(
      'escrita com o CSRF do outro participante é recusada',
      (await write({ 'X-CSRF-Token': sb.csrf })).status === 403,
    );
    check(
      'eventos (WebSocket) passam pelo proxy com a sessão certa',
      (await websocketStatus(a.https, sa.cookie, ca)) === 101,
    );
    check('eventos recusam a sessão do outro nó', (await websocketStatus(b.https, sa.cookie, ca)) === 401);

    check(
      'sair encerra a sessão',
      (await write({ 'X-CSRF-Token': sa.csrf })).status === 204 && (await get(a, sa, '/v1/agents')).status === 401,
    );
    check('sair em A não afeta B', (await get(b, sb, '/v1/agents')).status === 200);

    const again = await open(a, await pairingCode(a));
    const list = await request(a.direct, 'GET', '/v1/devices', { headers: { Authorization: `Bearer ${a.token}` } });
    const live = list.json.filter((device) => device.platform === 'web' && !device.revoked_at);
    assert.equal(live.length, 1, 'um dispositivo web ativo');
    await request(a.direct, 'DELETE', `/v1/devices/${live[0].id}`, { headers: { Authorization: `Bearer ${a.token}` } });
    check('revogar o dispositivo derruba a sessão', (await get(a, again, '/v1/agents')).status === 401);

    b.child.kill('SIGTERM');
    await new Promise((resolve) => b.child.once('exit', resolve));
    check(
      'com o nó fora do ar o proxy responde erro, sem conteúdo do nó',
      (await get(b, sb, '/v1/agents')).status === 502,
    );
    await startNode(b);
    check('reiniciar o nó encerra as sessões e pede novo código', (await get(b, sb, '/v1/agents')).status === 401);
    const back = await open(b, await pairingCode(b));
    check('um código novo volta a entrar após o reinício', (await get(b, back, '/v1/agents')).status === 200);

    const proxyLogs = await run('docker', ['logs', container], { maxBuffer: 1 << 24 });
    check(
      'nenhum segredo do ensaio aparece nos logs dos nós e do proxy',
      logsContainNoSecrets(logs, proxyLogs, secrets),
    );
  } finally {
    await run('docker', ['rm', '-f', container]).catch(() => undefined);
    for (const child of children) if (child.exitCode === null && child.signalCode === null) child.kill('SIGKILL');
    await rm(work, { recursive: true, force: true });
  }
}

try {
  await main();
} catch (error) {
  let message = error.message;
  for (const secret of secrets) message = message.replaceAll(secret, '[oculto]');
  check(`ensaio interrompido: ${message}`, false);
}
if (values.summary)
  await appendFile(
    path.resolve(values.summary),
    `${[
      '### TLS e isolamento do Web com dois nós (#204, #188)',
      '',
      '| Verificação | Resultado |',
      '|---|---|',
      ...results.map(({ name, ok }) => `| ${name} | ${ok ? 'PASSOU' : 'FALHOU'} |`),
      '',
      'CA interna do Caddy e nós locais. Faltam o nó de referência, o certificado público, pessoas reais e o aceite humano.',
      '',
    ].join('\n')}\n`,
  );
process.exitCode = results.length > 0 && results.every(({ ok }) => ok) ? 0 : 1;
