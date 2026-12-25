// Desktop E2E: the packaged-shape app (dist/) with the real daemon and the fake
// Codex CLI. Each test gets a fresh profile, database and port.
import { existsSync, mkdirSync, readFileSync, unlinkSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { expect, FAKE_REPLY, fixturesDir, onboard, send, startConversation, t, test } from './app';

test('onboarding cria conta, agente e mantém a fronteira IPC fechada', async ({ desktop }) => {
  const { page } = desktop;
  await expect(page.getByRole('heading', { name: t('navAgents') })).toBeVisible();
  await expect(page.getByText(t('agentNeedsAccount'))).toBeVisible();

  await onboard(page);
  await expect(page.locator('.list li').filter({ hasText: 'Agente E2E' })).toContainText(t('agentStatusActive'));

  // The renderer sees only the bridge: no Node, no ipcRenderer, no extra methods.
  const surface = await page.evaluate(() => ({
    bridge: Object.keys(window.calango).sort(),
    require: typeof (window as { require?: unknown }).require,
    process: typeof (window as { process?: unknown }).process,
    ipcRenderer: typeof (window as { ipcRenderer?: unknown }).ipcRenderer,
  }));
  expect(surface).toEqual({
    bridge: [
      'browser',
      'getConnection',
      'getLoginItemSettings',
      'getNodeInfo',
      'getState',
      'onPtyClosed',
      'onPtyOutput',
      'onQuickConversation',
      'onShortcutUnavailable',
      'onState',
      'ptyAttach',
      'ptyDetach',
      'ptyInput',
      'ptyResize',
      'setLaunchAtLogin',
    ],
    require: 'undefined',
    process: 'undefined',
    ipcRenderer: 'undefined',
  });
  // The main process validates IPC arguments.
  await expect(page.evaluate(() => window.calango.setLaunchAtLogin('yes' as unknown as boolean))).rejects.toThrow(
    /must be a boolean/,
  );
  // New windows and navigation away from the app origin are refused.
  expect(await page.evaluate(() => window.open('https://example.com') === null)).toBe(true);
  await page.evaluate(() => {
    window.location.href = 'https://example.com/';
  });
  await page.waitForTimeout(500);
  expect(page.url()).toBe('app://calango/');
  expect(desktop.app.windows()).toHaveLength(1);
});

test('chat responde pelo provider fake e o uso aparece', async ({ desktop }) => {
  const { page } = desktop;
  await onboard(page);
  await startConversation(page, 'Conversa E2E');
  await send(page, 'Olá, agente');

  await expect(page.locator('.message').filter({ hasText: 'Olá, agente' })).toBeVisible();
  await expect(page.locator('.message').filter({ hasText: FAKE_REPLY })).toBeVisible();
  await expect(page.locator('.run')).toContainText(t('runDone'));

  await page.getByRole('button', { name: t('navUsage'), exact: true }).click();
  const row = page.locator('table tbody tr').first();
  await expect(row).toBeVisible();
  const tokensIn = Number(await row.locator('td').nth(1).innerText());
  const tokensOut = Number(await row.locator('td').nth(2).innerText());
  expect(tokensIn).toBeGreaterThan(0);
  expect(tokensOut).toBeGreaterThan(0);
});

test('cancelar interrompe uma execução em andamento', async ({ desktop }) => {
  const { page } = desktop;
  await onboard(page);
  await startConversation(page, 'Cancelamento');
  await send(page, 'Demore bastante [e2e:slow]');

  const run = page.locator('.run');
  await expect(run).toContainText(t('runRunning'));
  await run.getByRole('button', { name: t('actionStop') }).click();
  await expect(run).toContainText(t('runStopped'));
  await expect(run.getByRole('button', { name: t('actionStop') })).toHaveCount(0);
  await expect(page.locator('.message').filter({ hasText: FAKE_REPLY })).toHaveCount(0);
});

test('catálogo MCP local é consultado somente após clicar e não chama ferramenta', async ({ desktop }, testInfo) => {
  const { page, api } = desktop;
  const audit = testInfo.outputPath('mcp-catalog-methods.txt');
  mkdirSync(path.dirname(audit), { recursive: true });
  const name = 'catalogo-mcp-e2e';
  const fixture = 'fake-mcp-catalog.mjs';
  const settings = page.getByRole('button', { name: t('navSettings'), exact: true });
  await settings.click();
  // The empty catalog requires a successful list from the daemon, unlike the nav button.
  await expect(page.getByText(t('settingsConnectorEmpty'), { exact: true })).toBeVisible();
  await api('POST', '/v1/connectors', {
    name,
    transport: 'stdio',
    command: process.execPath,
    args: [path.join(fixturesDir, fixture), audit],
  });

  await page.getByRole('button', { name: t('navAgents'), exact: true }).click();
  await expect(page.getByRole('heading', { name: t('navAgents'), exact: true })).toBeVisible();
  await settings.click();
  const row = page.getByRole('listitem').filter({ has: page.getByText(name, { exact: true }) });
  await expect(row.getByText(t('settingsConnectorStdio'), { exact: true })).toBeVisible();
  await expect(page.getByText(fixture, { exact: false })).toHaveCount(0);
  expect(existsSync(audit)).toBe(false);

  await row.getByRole('button', { name: t('settingsConnectorTest'), exact: true }).click();
  await expect(row.getByText(t('settingsConnectorToolCount').replace('{count}', '1'), { exact: true })).toBeVisible();
  expect(readFileSync(audit, 'utf8')).toBe('spawn\nserver/discover\ninitialize\ntools/list\n');
});

test('escrita por conector espera aprovação e segue depois de aprovada', async ({ desktop }, testInfo) => {
  const { page, api } = desktop;
  const effects = testInfo.outputPath('connector-effects.txt');
  mkdirSync(path.dirname(effects), { recursive: true });
  await onboard(page);

  // Connector setup has no screen yet, so it goes through the same local API the app uses.
  const [agent] = await api<{ id: string }[]>('GET', '/v1/agents');
  const connector = await api<{ id: string }>('POST', '/v1/connectors', {
    name: 'notas',
    transport: 'stdio',
    command: process.execPath,
    args: [path.join(fixturesDir, 'fake-mcp.mjs'), effects],
  });
  await api('PUT', `/v1/agents/${agent.id}/tools/${connector.id}`, { access: 'write' });

  await startConversation(page, 'Aprovação');
  await send(page, 'Salve uma nota [e2e:tool]');

  await expect(page.locator('.run')).toContainText(t('runWaitingApproval'));
  // The menu counts pending approvals in the description, so the button name stays the same.
  const approvalsNav = page.getByRole('button', { name: t('navApprovals'), exact: true });
  await expect(approvalsNav).toHaveAccessibleDescription(`1 ${t('navPending')}`);
  const approval = page.locator('li.approval');
  await expect(approval).toContainText(/notas\/.*\/create_note/);
  const [pending] = await api<{ id: string }[]>('GET', '/v1/approvals?status=pending');
  expect(pending).toBeDefined();
  expect(existsSync(effects)).toBe(false);
  await approval.getByRole('button', { name: t('actionApprove'), exact: true }).click();

  await expect(page.locator('.message').filter({ hasText: 'nota salva: nota do teste E2E' })).toBeVisible();
  await expect(page.locator('.run')).toContainText(t('runDone'));
  const [approved] = await api<{ id: string; outcome: string }[]>('GET', '/v1/approvals?status=approved');
  expect(approved).toMatchObject({ id: pending.id, outcome: 'completed' });
  expect(readFileSync(effects, 'utf8')).toBe('nota do teste E2E\n');
  await expect(api('POST', `/v1/approvals/${pending.id}/decide`, { decision: 'approve' })).rejects.toThrow(/409/);
  expect(readFileSync(effects, 'utf8')).toBe('nota do teste E2E\n');

  await approvalsNav.click();
  await expect(page.getByText(t('approvalEmpty'))).toBeVisible();
  await expect(approvalsNav).toHaveAccessibleDescription('');
});

test('recusar ação externa não executa o conector e impede segunda decisão', async ({ desktop }, testInfo) => {
  const { page, api } = desktop;
  const effects = testInfo.outputPath('connector-effects.txt');
  mkdirSync(path.dirname(effects), { recursive: true });
  await onboard(page);

  const [agent] = await api<{ id: string }[]>('GET', '/v1/agents');
  const connector = await api<{ id: string }>('POST', '/v1/connectors', {
    name: 'notas',
    transport: 'stdio',
    command: process.execPath,
    args: [path.join(fixturesDir, 'fake-mcp.mjs'), effects],
  });
  await api('PUT', `/v1/agents/${agent.id}/tools/${connector.id}`, { access: 'write' });

  await startConversation(page, 'Recusa');
  await send(page, 'Salve uma nota [e2e:tool]');
  await expect(page.locator('.run')).toContainText(t('runWaitingApproval'));

  const [pending] = await api<{ id: string }[]>('GET', '/v1/approvals?status=pending');
  expect(pending).toBeDefined();
  expect(existsSync(effects)).toBe(false);
  await page
    .locator('li.approval')
    .getByRole('button', { name: t('actionDeny'), exact: true })
    .click();

  await expect(page.locator('.message').filter({ hasText: 'The person denied this action.' })).toBeVisible();
  await expect(page.locator('.run')).toContainText(t('runDone'));
  const [denied] = await api<{ id: string; status: string; outcome: string }[]>('GET', '/v1/approvals?status=denied');
  expect(denied).toMatchObject({ id: pending.id, status: 'denied', outcome: 'not_run' });
  await expect(api('POST', `/v1/approvals/${pending.id}/decide`, { decision: 'approve' })).rejects.toThrow(/409/);
  expect(existsSync(effects)).toBe(false);
});

test('decisões concorrentes de aprovação produzem um único efeito', async ({ desktop }, testInfo) => {
  const { page, api } = desktop;
  const effects = testInfo.outputPath('connector-effects.txt');
  mkdirSync(path.dirname(effects), { recursive: true });
  await onboard(page);

  const [agent] = await api<{ id: string }[]>('GET', '/v1/agents');
  const connector = await api<{ id: string }>('POST', '/v1/connectors', {
    name: 'notas',
    transport: 'stdio',
    command: process.execPath,
    args: [path.join(fixturesDir, 'fake-mcp.mjs'), effects],
  });
  await api('PUT', `/v1/agents/${agent.id}/tools/${connector.id}`, { access: 'write' });

  await startConversation(page, 'Decisões concorrentes');
  await send(page, 'Salve uma nota [e2e:tool]');
  await expect(page.locator('.run')).toContainText(t('runWaitingApproval'));

  const [pending] = await api<{ id: string }[]>('GET', '/v1/approvals?status=pending');
  expect(pending).toBeDefined();
  expect(existsSync(effects)).toBe(false);

  const decide = () => api('POST', `/v1/approvals/${pending.id}/decide`, { decision: 'approve' });
  const decisions = await Promise.allSettled([decide(), decide()]);
  expect(decisions.map((decision) => decision.status).sort()).toEqual(['fulfilled', 'rejected']);
  for (const decision of decisions) {
    if (decision.status === 'rejected') {
      expect(String(decision.reason)).toMatch(/409/);
    }
  }

  await expect(page.locator('.run')).toContainText(t('runDone'));
  const [approved] = await api<{ id: string; outcome: string }[]>('GET', '/v1/approvals?status=approved');
  expect(approved).toMatchObject({ id: pending.id, outcome: 'completed' });
  expect(readFileSync(effects, 'utf8')).toBe('nota do teste E2E\n');
});

test('tema escolhido nas configurações vale na hora e depois de recarregar', async ({ desktop }) => {
  const { page } = desktop;
  const html = page.locator('html');
  await expect(html).toHaveAttribute('data-theme', 'dark');

  await page.getByRole('button', { name: t('navSettings'), exact: true }).click();
  const theme = page.getByLabel(t('settingsTheme'));
  await theme.selectOption('light');
  await expect(html).toHaveAttribute('data-theme', 'light');

  await page.reload();
  await expect(html).toHaveAttribute('data-theme', 'light');

  // "Follow the system" tracks prefers-color-scheme while the app is open.
  await page.getByRole('button', { name: t('navSettings'), exact: true }).click();
  await page.getByLabel(t('settingsTheme')).selectOption('system');
  await page.emulateMedia({ colorScheme: 'dark' });
  await expect(html).toHaveAttribute('data-theme', 'dark');
  await page.emulateMedia({ colorScheme: 'light' });
  await expect(html).toHaveAttribute('data-theme', 'light');
});

test('terminal abre um shell, executa um comando e encerra a sessão', async ({ desktop }) => {
  const { page } = desktop;
  await page.getByRole('button', { name: t('navTerminal'), exact: true }).click();
  await expect(page.getByText(t('terminalEmpty'))).toBeVisible();

  await page.getByRole('button', { name: t('terminalNew') }).click();
  await expect(page.locator('.terminal-status')).toContainText(t('terminalConnected'));

  // The arithmetic makes the shell's output differ from the echoed input.
  await page.keyboard.type('echo calango-$((40+2))\n');
  await expect(page.locator('.terminal-host')).toContainText('calango-42');

  await page.getByRole('button', { name: t('terminalEnd') }).click();
  await expect(page.getByText(t('terminalEmpty'))).toBeVisible();
});

test('rotina é criada, pausada e retomada', async ({ desktop }) => {
  const { page } = desktop;
  await onboard(page);
  await page.getByRole('button', { name: t('navRoutines'), exact: true }).click();
  await expect(page.getByText(t('routineEmpty'))).toBeVisible();

  const form = page.locator('form');
  await form.getByLabel(t('routineName')).fill('Resumo diário');
  await form.getByLabel(t('routinePrompt')).fill('Resuma o dia');
  await form.getByLabel(t('routineTrigger')).selectOption('interval');
  await form.getByLabel(t('routineSchedule'), { exact: true }).fill('1h');
  await form.getByRole('button', { name: t('routineCreate') }).click();

  const item = page.locator('.list li').filter({ hasText: 'Resumo diário' });
  await expect(item).toContainText('1h');
  await item.getByRole('button', { name: t('routinePause') }).click();
  await expect(item.getByRole('button', { name: t('routineResume') })).toBeVisible();
  await item.getByRole('button', { name: t('routineResume') }).click();
  await expect(item.getByRole('button', { name: t('routinePause') })).toBeVisible();
});

test('app reinicia o daemon depois de uma queda sem perder dados', async ({ desktop }) => {
  const { page } = desktop;
  await onboard(page);
  const signedOut = path.join(desktop.fakeCodexHome, 'e2e-signed-out');
  writeFileSync(signedOut, '');
  await startConversation(page, 'Codex desconectado');
  await send(page, 'Mensagem com Codex desconectado.');
  await expect(page.locator('.run')).toContainText(t('runFailed'));
  await expect(page.getByText(FAKE_REPLY, { exact: true })).toHaveCount(0);
  expect(existsSync(path.join(desktop.fakeCodexHome, 'e2e-saw-signed-out-status'))).toBe(true);
  expect(existsSync(path.join(desktop.fakeCodexHome, 'e2e-exec-while-signed-out'))).toBe(false);
  unlinkSync(signedOut);

  const title = 'Conversa persistida antes da queda';
  const previous = 'Primeira mensagem, antes da reinicialização.';
  const next = 'Segunda mensagem, na mesma conversa.';
  await startConversation(page, title);
  await send(page, previous);
  const reply = page.locator('.message').filter({ has: page.getByText(FAKE_REPLY, { exact: true }) });
  await expect(reply).toHaveCount(1);

  const first = desktop.daemonPid();
  expect(first).toBeDefined();

  process.kill(first as number, 'SIGKILL');
  await expect(page.getByRole('heading', { name: t('daemonRetrying') })).toBeVisible();

  // A seção muda apenas por navegação; o reinício desmonta a tela sem redefini-la.
  await expect(page.getByRole('heading', { name: t('navConversations') })).toBeVisible({ timeout: 20_000 });
  await expect
    .poll(() => {
      const pid = desktop.daemonPid();
      return pid !== undefined && pid !== first;
    })
    .toBe(true);

  await page.getByRole('button', { name: t('navAgents'), exact: true }).click();
  await expect(page.getByRole('heading', { name: t('navAgents') })).toBeVisible();
  await expect(page.locator('.list li').filter({ hasText: 'Agente E2E' })).toBeVisible();

  // Reabre a mesma conversa com o token novo, sem reenviar o pedido anterior.
  await page.getByRole('button', { name: t('navConversations'), exact: true }).click();
  await page.getByRole('button', { name: title, exact: true }).click();
  const message = (text: string) => page.locator('.message').filter({ hasText: text });
  await expect(message(previous)).toHaveCount(1);
  await expect(reply).toHaveCount(1);
  await send(page, next);
  await expect(message(next)).toHaveCount(1);
  await expect(reply).toHaveCount(2);
  await expect(message(previous)).toHaveCount(1);
});

test('aprovação pendente sobrevive ao reinício e executa uma vez só', async ({ desktop }, testInfo) => {
  const { page, api } = desktop;
  const effects = testInfo.outputPath('connector-effects.txt');
  mkdirSync(path.dirname(effects), { recursive: true });
  await onboard(page);

  const [agent] = await api<{ id: string }[]>('GET', '/v1/agents');
  const connector = await api<{ id: string }>('POST', '/v1/connectors', {
    name: 'notas',
    transport: 'stdio',
    command: process.execPath,
    args: [path.join(fixturesDir, 'fake-mcp.mjs'), effects],
  });
  await api('PUT', `/v1/agents/${agent.id}/tools/${connector.id}`, { access: 'write' });

  await startConversation(page, 'Recuperação');
  await send(page, 'Salve uma nota [e2e:tool]');
  await expect(page.locator('.run')).toContainText(t('runWaitingApproval'));
  const [pending] = await api<{ id: string }[]>('GET', '/v1/approvals?status=pending');
  expect(pending).toBeDefined();

  // A interrupção acontece com a aprovação ainda pendente e sem efeito no conector.
  const first = desktop.daemonPid();
  expect(first).toBeDefined();
  process.kill(first as number, 'SIGKILL');
  await expect(page.getByRole('heading', { name: t('daemonRetrying') })).toBeVisible();
  await expect
    .poll(() => {
      const pid = desktop.daemonPid();
      return pid !== undefined && pid !== first;
    })
    .toBe(true);

  // Depois do reinício a mesma aprovação está pendente e decide uma única vez.
  const approvalsNav = page.getByRole('button', { name: t('navApprovals'), exact: true });
  await expect(approvalsNav).toBeEnabled({ timeout: 20_000 });
  await approvalsNav.click();
  const approval = page.locator('li').filter({ hasText: 'connector_write' });
  await expect(approval).toContainText(/notas\/.*\/create_note/);
  expect(existsSync(effects)).toBe(false);

  await approval.getByRole('button', { name: t('actionApprove'), exact: true }).click();
  await expect
    .poll(() => api<{ status: string; outcome: string }[]>('GET', '/v1/approvals?status=approved'))
    .toContainEqual(expect.objectContaining({ id: pending.id, outcome: 'completed' }));
  await expect.poll(() => (existsSync(effects) ? readFileSync(effects, 'utf8') : '')).toBe('nota do teste E2E\n');
  await expect(api('POST', `/v1/approvals/${pending.id}/decide`, { decision: 'approve' })).rejects.toThrow(/409/);
  expect(readFileSync(effects, 'utf8')).toBe('nota do teste E2E\n');
});

test('segredos não chegam ao renderer nem aos logs', async ({ desktop }) => {
  const { page, api } = desktop;
  const providerKey = `sk-ant-e2e-${Date.now().toString(36)}-fake`;
  await page.getByRole('button', { name: t('navAgents'), exact: true }).click();
  const accountForm = page.locator('form').filter({ has: page.getByLabel(t('accountKind')) });
  await accountForm.getByLabel(t('accountKind')).selectOption('anthropic');
  await accountForm.getByLabel(t('accountApiKey')).fill(providerKey);
  await accountForm.getByRole('button', { name: t('accountCreate') }).click();
  await expect(page.locator('.list li').filter({ hasText: 'anthropic/default' })).toBeVisible();
  await expect(accountForm.getByLabel(t('accountApiKey'))).toHaveValue('');

  // The API lists the vault item by name only.
  const items = await api<unknown[]>('GET', '/v1/vault');
  expect(JSON.stringify(items)).not.toContain(providerKey);

  const rendererState = await page.evaluate(() =>
    JSON.stringify({
      html: document.documentElement.outerHTML,
      local: { ...localStorage },
      session: { ...sessionStorage },
    }),
  );
  for (const secret of [providerKey, desktop.secrets.vaultKey]) {
    expect(rendererState).not.toContain(secret);
    expect(desktop.logs()).not.toContain(secret);
  }
  const conn = await page.evaluate(() => window.calango.getConnection());
  expect(desktop.logs()).not.toContain(conn.token);
});
