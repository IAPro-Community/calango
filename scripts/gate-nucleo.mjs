// Demonstração do núcleo (#31) com o daemon real, o relógio real e um nó descartável.
// Uso:
//   node scripts/gate-nucleo.mjs --binary <calango>
//   node scripts/gate-nucleo.mjs --binary <calango> --provider codex|anthropic --model <id> \
//     --token-limit <tokens> --prices <tarifa.json> --authorize-spend --report <arquivo.md>
// Sem --provider, usa o CLI simulado dos testes: prova o roteiro, não o aceite. Com provedor real,
// gasta da conta indicada e por isso exige --authorize-spend. O codex usa o login já feito nesta
// máquina; a chave da Anthropic é pedida sem eco. O relatório não tem mensagens, chaves nem caminhos.
// Leva cerca de dois minutos: a rotina espera o horário marcado e o agendador confere a cada 30 s.
import assert from 'node:assert/strict';
import { execFile, spawn } from 'node:child_process';
import { createHash, randomBytes, randomUUID } from 'node:crypto';
import { access, mkdir, mkdtemp, readFile, rm, symlink, writeFile } from 'node:fs/promises';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { createInterface } from 'node:readline/promises';
import { Writable } from 'node:stream';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import { isDeepStrictEqual, parseArgs, promisify } from 'node:util';

const run = promisify(execFile);
const fixtures = fileURLToPath(new URL('../apps/desktop/e2e/fixtures/', import.meta.url));
const TICK = 30_000;
const { values: opt } = parseArgs({
  options: {
    binary: { type: 'string' },
    provider: { type: 'string', default: 'simulado' },
    model: { type: 'string' },
    'token-limit': { type: 'string' },
    prices: { type: 'string' },
    'authorize-spend': { type: 'boolean', default: false },
    report: { type: 'string' },
  },
});
const real = opt.provider !== 'simulado';
// A conta por chave de API não recebe ferramentas do Calango; só os CLIs recebem.
const hasTools = opt.provider !== 'anthropic';
const kind = opt.provider === 'anthropic' ? 'anthropic' : 'codex';
const model = opt.model ?? 'modelo-simulado';
const results = [];
const secrets = [];
let logs = '';

function record(name, state, detail = '') {
  results.push({ name, state, detail });
  console.log(`${state.padEnd(8)} ${name}${detail ? ` (${detail})` : ''}`);
}
const check = (name, ok, detail) => record(name, ok ? 'PASSOU' : 'FALHOU', detail);

function validateOptions() {
  assert.ok(opt.binary, 'informe --binary');
  assert.ok(['simulado', 'codex', 'anthropic'].includes(opt.provider), '--provider aceita codex ou anthropic');
  if (!real) return;
  assert.ok(opt.model, 'com provedor real, informe --model');
  assert.match(opt['token-limit'] ?? '', /^[1-9]\d{0,11}$/, 'com provedor real, informe --token-limit');
  assert.ok(opt['authorize-spend'], 'provedor real gasta da sua conta: confirme com --authorize-spend');
}

async function until(what, timeout, probe) {
  const deadline = Date.now() + timeout;
  for (;;) {
    const value = await probe();
    if (value) return value;
    assert.ok(Date.now() < deadline, `prazo esgotado: ${what}`);
    await delay(250);
  }
}

async function freePort() {
  const server = net.createServer();
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address();
  await new Promise((resolve) => server.close(resolve));
  return port;
}

async function which(name) {
  for (const dir of (process.env.PATH ?? '').split(path.delimiter)) {
    const file = path.join(dir, name);
    if (
      dir &&
      (await access(file).then(
        () => true,
        () => false,
      ))
    )
      return file;
  }
  throw new Error(`${name} não encontrado no PATH`);
}

async function askKey() {
  assert.ok(process.stdin.isTTY, 'a chave da Anthropic é pedida no terminal');
  process.stderr.write('Chave de API da Anthropic (não aparece na tela): ');
  const silent = new Writable({ write: (_chunk, _encoding, done) => done() });
  const prompt = createInterface({
    input: process.stdin,
    output: silent,
    terminal: true,
  });
  const key = (await prompt.question('')).trim();
  prompt.close();
  process.stderr.write('\n');
  assert.match(key, /^[A-Za-z0-9_-]{8,}$/, 'a chave está vazia ou tem caractere inesperado');
  return key;
}

async function main() {
  validateOptions();
  const binary = path.resolve(opt.binary);
  const fingerprint = createHash('sha256')
    .update(await readFile(binary))
    .digest('hex');
  const apiKey = kind === 'anthropic' ? await askKey() : '';
  const work = await mkdtemp(path.join(os.tmpdir(), 'calango-nucleo-'));
  const effects = path.join(work, 'efeitos.txt');
  let daemon = null;
  let usage = null;
  try {
    for (const dir of ['bin', 'home', 'data']) await mkdir(path.join(work, dir), { mode: 0o700 });
    // Só node e o CLI do provedor ficam ao alcance do daemon.
    await symlink(process.execPath, path.join(work, 'bin', 'node'));
    if (kind === 'codex')
      await symlink(
        real ? await which('codex') : path.join(fixtures, 'fake-codex.mjs'),
        path.join(work, 'bin', 'codex'),
      );
    const vaultKey = randomBytes(32).toString('base64');
    secrets.push(vaultKey, ...(apiKey ? [apiKey] : []));
    await writeFile(path.join(work, 'vault.key'), vaultKey, { mode: 0o600 });
    let prices = opt.prices && path.resolve(opt.prices);
    if (!real) {
      prices = path.join(work, 'tarifa.json');
      const tariff = {
        input_per_million: 1_000_000,
        output_per_million: 2_000_000,
      };
      await writeFile(
        prices,
        JSON.stringify({
          version: 'simulada',
          currency: 'USD',
          models: { [`codex/default/${model}`]: tariff },
        }),
      );
    }
    const port = await freePort();
    const env = {
      PATH: [path.join(work, 'bin'), '/usr/bin', '/bin'].join(path.delimiter),
      HOME: path.join(work, 'home'),
      XDG_CONFIG_HOME: path.join(work, 'home', '.config'),
      TMPDIR: work,
      LANG: 'C.UTF-8',
      CALANGO_DATA_DIR: path.join(work, 'data'),
      CALANGO_ADDR: `127.0.0.1:${port}`,
      CALANGO_VAULT_KEY_FILE: path.join(work, 'vault.key'),
      CODEX_HOME: real ? (process.env.CODEX_HOME ?? path.join(os.homedir(), '.codex')) : path.join(work, 'home'),
      ...(process.env.TZ ? { TZ: process.env.TZ } : {}),
      ...(prices ? { CALANGO_PRICE_TABLE_FILE: prices } : {}),
    };
    const start = async () => {
      daemon = spawn(binary, [], {
        cwd: work,
        env,
        stdio: ['ignore', 'pipe', 'pipe'],
      });
      for (const stream of [daemon.stdout, daemon.stderr]) {
        stream.on('data', (chunk) => {
          logs += chunk;
        });
      }
      await until('daemon pronto', 30_000, async () => {
        assert.equal(daemon.exitCode, null, 'o daemon saiu antes de ficar pronto');
        return fetch(`http://127.0.0.1:${port}/healthz`).then(
          (response) => response.ok,
          () => false,
        );
      });
      return daemon.pid;
    };
    const stop = async () => {
      if (!daemon || daemon.exitCode !== null) return;
      const exited = new Promise((resolve) => daemon.once('exit', resolve));
      daemon.kill('SIGTERM');
      if ((await Promise.race([exited, delay(20_000, 'timeout', { ref: false })])) === 'timeout') {
        daemon.kill('SIGKILL');
        throw new Error('o daemon não encerrou a pedido');
      }
    };
    const stopQuietly = () => stop().catch((error) => console.error(error.message));

    try {
      const firstPid = await start();
      const token = (await run(binary, ['print-token'], { env })).stdout.trim();
      secrets.push(token);
      const api = async (method, route, body, accepted = [200, 201, 202]) => {
        const response = await fetch(`http://127.0.0.1:${port}${route}`, {
          method,
          headers: {
            Authorization: `Bearer ${token}`,
            'Content-Type': 'application/json',
            ...(method === 'POST' ? { 'Idempotency-Key': randomUUID() } : {}),
          },
          body: body && JSON.stringify(body),
        });
        const text = await response.text();
        assert.ok(accepted.includes(response.status), `${method} ${route.split('?')[0]} respondeu ${response.status}`);
        return response.headers.get('content-type')?.includes('application/json') ? JSON.parse(text) : text;
      };

      await api('PATCH', '/v1/maestro/settings', { auto_update: false });
      const existing = (await api('GET', '/v1/provider-accounts')).find((a) => a.key === `${kind}/default`);
      const account =
        existing ??
        (await api('POST', '/v1/provider-accounts', {
          kind,
          label: 'default',
        }));
      if (apiKey) await api('PUT', `/v1/vault/${account.secret_item}`, { value: apiKey });
      const agent = await api('POST', '/v1/agents', {
        name: 'Demonstração do núcleo',
        token_limit_month: Number(opt['token-limit'] ?? 1_000_000),
        approval_level: 'sensitive',
        providers: [{ account_id: account.id, model }],
      });
      const send = async (body) => {
        const conversation = await api('POST', '/v1/conversations', {
          agent_id: agent.id,
        });
        const sent = await api('POST', `/v1/conversations/${conversation.id}/messages`, { body });
        return { conversation: conversation.id, run: sent.run.id };
      };
      const finished = (id) =>
        until('fim da execução', 300_000, async () => {
          const detail = await api('GET', `/v1/runs/${id}`);
          return ['done', 'failed', 'stopped'].includes(detail.status) && detail;
        });

      // A rotina é criada primeiro para o horário chegar enquanto o resto roda.
      const due = new Date(Math.ceil((Date.now() + 20_000) / 60_000) * 60_000);
      const routine = await api('POST', '/v1/routines', {
        agent_id: agent.id,
        name: 'Demonstração agendada',
        prompt: 'Responda apenas: rotina executada.',
        trigger_kind: 'cron',
        schedule: `${due.getMinutes()} ${due.getHours()} * * *`,
        max_retries: 0,
      });

      const talk = await send('Responda apenas: olá.');
      const talked = await finished(talk.run);
      const messages = (id) => api('GET', `/v1/conversations/${id}/messages`);
      const answered = (await messages(talk.conversation)).some((m) => m.author_kind === 'agent' && m.body.trim());
      check('Conversa respondida e gravada', talked.status === 'done' && answered, talked.error_code);
      check('Tokens medidos na conversa', talked.tokens_in > 0 && talked.tokens_out > 0);

      const conversations = [talk.conversation];
      const effectCount = async () =>
        (await readFile(effects, 'utf8').catch(() => '')).split('\n').filter(Boolean).length;
      if (hasTools) {
        const connector = await api('POST', '/v1/connectors', {
          name: 'destino-de-teste',
          transport: 'stdio',
          command: process.execPath,
          args: [path.join(fixtures, 'fake-mcp.mjs'), effects],
        });
        await api('PUT', `/v1/agents/${agent.id}/tools/${connector.id}`, { access: 'write' }, [200, 201, 204]);
        const act = async (decision) => {
          const before = await effectCount();
          const sent = await send(
            `Use a ferramenta create_note uma única vez, com o texto "nota do teste", e diga o resultado.${real ? '' : ' [e2e:tool]'}`,
          );
          conversations.push(sent.conversation);
          const pending = await until('pedido de aprovação', 300_000, async () => {
            const found = (await api('GET', '/v1/approvals?status=pending')).find((a) => a.run_id === sent.run);
            if (found) return found;
            const detail = await api('GET', `/v1/runs/${sent.run}`);
            assert.ok(!['done', 'failed', 'stopped'].includes(detail.status), 'o agente terminou sem pedir aprovação');
            return null;
          });
          const waiting = await api('GET', `/v1/runs/${sent.run}`);
          const quiet = (await effectCount()) === before && waiting.status === 'waiting_approval';
          await api('POST', `/v1/approvals/${pending.id}/decide`, { decision });
          await finished(sent.run);
          const receipt = (await api('GET', '/v1/approvals')).find((a) => a.id === pending.id);
          return { quiet, receipt, added: (await effectCount()) - before };
        };
        const approved = await act('approve');
        check('Nada acontece antes da decisão', approved.quiet);
        check(
          'Aprovada: um único efeito, com recibo',
          approved.added === 1 && approved.receipt.outcome === 'completed',
        );
        const denied = await act('deny');
        check('Negada: nenhum efeito, com recibo', denied.added === 0 && denied.receipt.outcome === 'not_run');
      } else {
        record('Aprovação e negativa de ação externa', 'PENDENTE', 'esta conta não recebe ferramentas; use o codex');
      }

      const occurrence = await until('rotina no horário', due - Date.now() + 2 * TICK + 300_000, async () => {
        const [first] = await api('GET', `/v1/routines/${routine.id}/runs`);
        return first && ['done', 'failed'].includes(first.status) && first;
      });
      const routineRun = await api('GET', `/v1/runs/${occurrence.run_id}`);
      const late = new Date(routineRun.started_at) - due;
      check(
        'Rotina executada no horário marcado',
        occurrence.status === 'done' && +new Date(occurrence.scheduled_for) === +due && late >= 0 && late <= 2 * TICK,
        `${Math.round(late / 1000)} s depois do horário`,
      );

      const snapshot = async () => ({
        messages: await Promise.all(conversations.map(messages)),
        occurrences: await api('GET', `/v1/routines/${routine.id}/runs`),
        approvals: await api('GET', '/v1/approvals'),
        usage: await api('GET', '/v1/usage?group_by=model'),
        effects: await effectCount(),
      });
      const before = await snapshot();
      await stop();
      check('Daemon reiniciado', (await start()) !== firstPid);
      check('Tudo igual depois do reinício', isDeepStrictEqual(await snapshot(), before));
      await delay(TICK + 5_000);
      check('Nada é repetido depois do reinício', isDeepStrictEqual(await snapshot(), before));

      check('Trilha de auditoria íntegra', (await api('GET', '/v1/audit/verify')).ok === true);
      const exported = await api('GET', '/v1/audit/export');
      if (hasTools) check('Decisões registradas na auditoria', exported.split('"approval.decided"').length - 1 === 2);
      check(
        'Nenhuma credencial na auditoria nem nos logs',
        secrets.every((secret) => !exported.includes(secret) && !logs.includes(secret)),
      );
      [usage] = before.usage;
      check('Consumo registrado', before.usage.length === 1 && usage.tokens_in > 0);
      if (prices)
        check('Custo calculado pela tarifa', usage.cost_unknown_rows === 0 && usage.cost_estimated_micros === 0);
      else record('Custo calculado pela tarifa', 'PENDENTE', 'sem --prices, o custo fica desconhecido');
      record('Custo comparado com o painel do provedor', 'PENDENTE', 'conferência da pessoa');
    } finally {
      await stopQuietly();
    }
  } finally {
    await rm(work, { recursive: true, force: true, maxRetries: 5 });
    await writeReport(fingerprint, usage);
  }
}

async function writeReport(fingerprint, usage) {
  if (!opt.report) return;
  const lines = [
    '## Demonstração do núcleo (#31)',
    '',
    real
      ? 'Executada com provedor real. O aceite é dos mantenedores.'
      : '**Provedor simulado: prova o roteiro, não vale como aceite.**',
    '',
    `- Daemon: SHA-256 \`${fingerprint}\``,
    `- Ambiente: ${os.platform()} ${os.arch()}, Node ${process.version}`,
    `- Provedor e modelo: ${opt.provider}, \`${model}\``,
    ...(usage
      ? [
          `- Tokens: ${usage.tokens_in} de entrada e ${usage.tokens_out} de saída`,
          `- Custo calculado: US$ ${(usage.cost_known_micros / 1e6).toFixed(6)}; linhas sem custo: ${usage.cost_unknown_rows}`,
        ]
      : []),
    '',
    '| Item | Resultado | Detalhe |',
    '|---|---|---|',
    ...results.map(({ name, state, detail }) => `| ${name} | ${state} | ${detail} |`),
  ];
  await writeFile(opt.report, `${lines.join('\n')}\n`, { mode: 0o600 });
}

try {
  await main();
} catch (error) {
  let message = String(error?.message ?? error);
  for (const secret of secrets) message = message.replaceAll(secret, '[oculto]');
  console.error(`interrompido: ${message}`);
  process.exitCode = 2;
}
if (results.some(({ state }) => state === 'FALHOU')) process.exitCode = 1;
