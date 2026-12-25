// Web gate evidence (#188): the criteria that were only covered by unit tests or by
// manual description — reconnection without duplication, a denied approval with no side
// effect, stopping a run, and the cost/history of the daily plan. The fake provider and the fake MCP
// server keep every value disposable; nothing here touches a real profile or provider.
import { existsSync, mkdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import type { Browser, Page } from '@playwright/test';
import { expect, FAKE_REPLY, fixturesDir, onboard, t, test, type Desktop } from './app';

async function webContext(browser: Browser, desktop: Desktop) {
  const { baseUrl } = await desktop.page.evaluate(() => window.calango.getConnection());
  const context = await browser.newContext({ locale: 'en-US', viewport: { width: 1280, height: 900 } });
  return { baseUrl, context, page: await context.newPage() };
}

async function pair(page: Page, desktop: Desktop, baseUrl: string, name: string) {
  const { code } = await desktop.api<{ code: string }>('POST', '/v1/pairing-codes', { scope: 'full' });
  await page.goto(`${baseUrl}/web/`);
  await page.getByLabel(t('webLoginCodeLabel')).fill(code);
  await page.getByLabel(t('webLoginDeviceName')).fill(name);
  await page.getByRole('button', { name: t('webLoginSubmit') }).click();
  await expect(page.getByRole('navigation')).toBeVisible();
}

async function openConversation(page: Page, title: string) {
  await page
    .getByRole('navigation')
    .getByRole('button', { name: t('navConversations'), exact: true })
    .click();
  await page.getByRole('button', { name: t('actionNewConversation'), exact: true }).click();
  await page.getByLabel(t('conversationTitleLabel')).fill(title);
  await page.getByRole('button', { name: t('actionNewConversation'), exact: true }).click();
  await expect(page.getByRole('log')).toBeVisible();
}

async function sendWeb(page: Page, message: string) {
  await page.getByRole('textbox', { name: t('conversationMessageLabel'), exact: true }).fill(message);
  await page.getByRole('button', { name: t('actionSend'), exact: true }).click();
}

// Pick the next routine time in the same OS time zone as the daemon, which uses
// time.Local. The API assertion below is the guard against any clock/zone mismatch.
async function setFuturePlanTime(page: Page, desktop: Desktop) {
  const time = await desktop.app.evaluate(() => {
    const future = new Date(Date.now() + 12 * 60 * 60 * 1000);
    return [future.getHours(), future.getMinutes()].map((part) => String(part).padStart(2, '0')).join(':');
  });
  await page.getByLabel(t('webPlanTimeLabel')).fill(time);
}

async function getFuturePlan(desktop: Desktop) {
  const routines = await desktop.api<{ id: string; next_run_at: string }[]>('GET', '/v1/routines');
  expect(routines).toHaveLength(1);
  const [routine] = routines;
  // Both tests finish within 150 seconds. A cron tick cannot become due while they run.
  expect(Date.parse(routine.next_run_at)).toBeGreaterThan(Date.now() + 150_000);
  return routine;
}

async function listPlanOccurrences(desktop: Desktop, routineId: string) {
  return desktop.api<{ occurrence_id: string; status: string }[]>('GET', `/v1/routines/${routineId}/runs`);
}

async function expectManualOccurrences(desktop: Desktop, routineId: string, states: string[]) {
  await expect
    .poll(
      async () => {
        const rows = await listPlanOccurrences(desktop, routineId);
        return rows.map((row) => ({
          manual: row.occurrence_id.startsWith(`${routineId}@manual:`),
          status: row.status,
        }));
      },
      { timeout: 60_000 },
    )
    .toEqual(states.map((status) => ({ manual: true, status })));
  const rows = await listPlanOccurrences(desktop, routineId);
  expect(rows).toHaveLength(states.length);
  expect(new Set(rows.map((row) => row.occurrence_id)).size).toBe(states.length);
}

test('web: queda e reconexão anunciam o estado e não duplicam a mensagem', async ({ desktop, browser }) => {
  test.setTimeout(120_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  const page = web.page;

  // The route has to exist before the app opens its own socket, so the test can cut the
  // connection at a known moment instead of hoping the network drops it.
  let cut = false;
  const sockets: { close: () => void }[] = [];
  await page.routeWebSocket(/\/v1\/events/, (socket) => {
    sockets.push(socket);
    if (cut) {
      void socket.close();
      return;
    }
    socket.connectToServer();
  });

  try {
    await pair(page, desktop, web.baseUrl, 'Reconnect E2E');
    await openConversation(page, 'Reconnect E2E');
    await sendWeb(page, 'Hello before the cut');
    await expect(page.getByRole('log').getByText(FAKE_REPLY, { exact: true })).toBeVisible({ timeout: 30_000 });

    const banner = page.locator('output').filter({ hasText: /Reconnecting|Offline/ });
    cut = true;
    for (const socket of sockets) socket.close();
    await expect(banner).toBeVisible({ timeout: 20_000 });
    await expect(banner).toContainText(t('webConnectionReconnectingHint'));

    cut = false;
    await expect(banner).toBeHidden({ timeout: 45_000 });
    // A reconnect reloads the whole state; the hub does not replay, so the answer is
    // still there exactly once.
    await expect(page.getByRole('log').getByText(FAKE_REPLY, { exact: true })).toHaveCount(1);
  } finally {
    await web.context.close();
  }
});

test('web: negar aprovação não executa a ação e registra o motivo', async ({ desktop, browser }, testInfo) => {
  test.setTimeout(120_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  const page = web.page;

  try {
    await pair(page, desktop, web.baseUrl, 'Deny E2E');
    const effects = testInfo.outputPath('deny-effects.txt');
    mkdirSync(path.dirname(effects), { recursive: true });
    const [agent] = await desktop.api<{ id: string }[]>('GET', '/v1/agents');
    const connector = await desktop.api<{ id: string }>('POST', '/v1/connectors', {
      name: 'notas',
      transport: 'stdio',
      command: process.execPath,
      args: [path.join(fixturesDir, 'fake-mcp.mjs'), effects],
    });
    await desktop.api('PUT', `/v1/agents/${agent.id}/tools/${connector.id}`, { access: 'write' });

    await openConversation(page, 'Deny E2E');
    await sendWeb(page, 'Salve uma nota [e2e:tool]');
    await expect.poll(async () => (await desktop.api<unknown[]>('GET', '/v1/approvals?status=pending')).length).toBe(1);

    // The Today screen warns about the pending action and links to Approvals; the decision
    // itself is only offered there.
    await page
      .getByRole('navigation')
      .getByRole('button', { name: t('webNavToday'), exact: true })
      .click();
    const main = page.getByRole('main');
    await expect(main.getByText(`1 ${t('navPending')}`, { exact: true })).toBeVisible({ timeout: 15_000 });
    await expect(main.getByRole('button', { name: t('actionDeny'), exact: true })).toHaveCount(0);
    await main.getByRole('button', { name: t('navApprovals'), exact: true }).click();
    await page.getByRole('button', { name: t('actionDeny'), exact: true }).click();
    await expect
      .poll(async () => {
        const [denied] = await desktop.api<{ outcome: string }[]>('GET', '/v1/approvals?status=denied');
        return denied?.outcome;
      })
      .toBe('not_run');
    // The decision is recorded, but the tool never runs: the fixture only writes the file
    // when the tool is actually invoked.
    expect(existsSync(effects)).toBe(false);
    // The receipt shows up twice on purpose — once as the status badge, once as the
    // outcome line — so the assertion accepts any of them.
    await expect(page.getByText(t('webApprovalOutcomeNotRun'), { exact: false }).first()).toBeVisible();
  } finally {
    await web.context.close();
  }
});

test('web: parar uma execução encerra a run e sobrevive à recarga sem duplicar', async ({ desktop, browser }) => {
  test.setTimeout(120_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  const page = web.page;

  try {
    await pair(page, desktop, web.baseUrl, 'Cancel E2E');
    await openConversation(page, 'Cancel E2E');
    await sendWeb(page, 'Demore bastante [e2e:slow]');

    const stop = page.getByRole('button', { name: t('actionStop'), exact: true });
    await expect(stop).toBeVisible({ timeout: 30_000 });
    await stop.click();
    await expect(page.getByText(t('runStopped'), { exact: true })).toBeVisible({ timeout: 30_000 });
    await expect(stop).toHaveCount(0);
    const [conversation] = await desktop.api<{ id: string }[]>('GET', '/v1/conversations');
    const stored = await desktop.api<{ author_kind: string }[]>('GET', `/v1/conversations/${conversation.id}/messages`);
    expect(stored.filter((message) => message.author_kind === 'person')).toHaveLength(1);
    expect(stored.filter((message) => message.author_kind === 'agent')).toHaveLength(0);

    // A reload rebuilds the state from REST: the message is there once and no answer
    // appears for the stopped run. The person bubble carries a screen-reader prefix, so
    // the body is matched as a substring.
    await page.reload();
    await expect(page.getByRole('navigation')).toBeVisible();
    await page
      .getByRole('navigation')
      .getByRole('button', { name: t('navConversations'), exact: true })
      .click();
    await page.getByRole('button', { name: 'Cancel E2E' }).first().click();
    await expect(page.getByRole('log').getByText('Demore bastante [e2e:slow]', { exact: false })).toHaveCount(1);
    await expect(page.getByRole('log').getByText(FAKE_REPLY, { exact: true })).toHaveCount(0);
  } finally {
    await web.context.close();
  }
});

test('web: editar horário da rotina diária persiste e exibe horário amigável', async ({ desktop, browser }) => {
  test.setTimeout(60_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  const page = web.page;

  try {
    await pair(page, desktop, web.baseUrl, 'Edit Routine E2E');
    // Create the daily plan routine at 08:00.
    await page.getByRole('button', { name: t('webPlanCreate'), exact: true }).click();
    await expect(page.getByRole('button', { name: t('webPlanRunNow'), exact: true })).toBeVisible({ timeout: 15_000 });

    // The schedule is displayed as a human-readable time, not raw cron.
    await expect(page.getByText('08:00', { exact: true })).toBeVisible();

    // Open the edit form, change the time to 09:30 and save.
    await page.getByRole('button', { name: t('webPlanEdit'), exact: true }).click();
    const timeInput = page.getByLabel(t('webPlanTimeLabel'));
    await timeInput.fill('09:30');
    await page.getByRole('button', { name: t('webPlanSaveChanges'), exact: true }).click();

    // After saving, the card shows the new time and hides the form.
    await expect(page.getByText('09:30', { exact: true })).toBeVisible({ timeout: 15_000 });
    await expect(page.getByRole('button', { name: t('webPlanSaveChanges'), exact: true })).toHaveCount(0);
    await expect(page.getByRole('button', { name: t('webPlanRunNow'), exact: true })).toBeVisible();

    // The daemon persisted the new schedule.
    await expect
      .poll(async () => {
        const [routine] = await desktop.api<{ schedule: string }[]>('GET', '/v1/routines');
        return routine?.schedule;
      })
      .toBe('30 9 * * *');
  } finally {
    await web.context.close();
  }
});

test('web: plano diário mostra histórico e custo depois de executar', async ({ desktop, browser }) => {
  test.setTimeout(120_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  const page = web.page;

  try {
    await pair(page, desktop, web.baseUrl, 'Plan E2E');
    await setFuturePlanTime(page, desktop);
    await page.getByLabel(t('routinePrompt')).fill('Planejar o dia do gate');
    await page.getByRole('button', { name: t('webPlanCreate'), exact: true }).click();
    const runNow = page.getByRole('button', { name: t('webPlanRunNow'), exact: true });
    await expect(runNow).toBeVisible();
    const routine = await getFuturePlan(desktop);
    expect(await listPlanOccurrences(desktop, routine.id)).toHaveLength(0);
    await runNow.click();
    await expect(page.getByText(FAKE_REPLY, { exact: true })).toBeVisible({ timeout: 35_000 });
    await expectManualOccurrences(desktop, routine.id, ['done']);

    // History: exactly the one manual occurrence is listed with a terminal state.
    const history = page.getByRole('region', { name: t('webPlanHistory'), exact: true });
    await expect(history.getByRole('listitem')).toHaveCount(1, { timeout: 30_000 });
    await expect(history.getByText(t('webPlanStateDone'), { exact: true })).toBeVisible({ timeout: 30_000 });
    // Cost: the three cards render the gateway amounts for the period, and the usage the
    // run actually spent is persisted (the fake provider reports 7 in / 3 out tokens).
    for (const label of [t('usageCostKnown'), t('usageCostEstimated'), t('usageCostUnknown')]) {
      await expect(page.getByText(label, { exact: true })).toBeVisible();
    }
    await expect
      .poll(async () => {
        const rows = await desktop.api<{ tokens_in: number }[]>('GET', '/v1/usage?group_by=routine');
        return rows.reduce((total, row) => total + row.tokens_in, 0);
      })
      .toBeGreaterThan(0);
  } finally {
    await web.context.close();
  }
});

test('web: aprovar ação externa executa a ferramenta uma única vez e registra recibo', async ({
  desktop,
  browser,
}, testInfo) => {
  test.setTimeout(120_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  const page = web.page;

  try {
    await pair(page, desktop, web.baseUrl, 'Approve E2E');
    const effects = testInfo.outputPath('approve-effects.txt');
    mkdirSync(path.dirname(effects), { recursive: true });
    const [agent] = await desktop.api<{ id: string }[]>('GET', '/v1/agents');
    const connector = await desktop.api<{ id: string }>('POST', '/v1/connectors', {
      name: 'notas',
      transport: 'stdio',
      command: process.execPath,
      args: [path.join(fixturesDir, 'fake-mcp.mjs'), effects],
    });
    await desktop.api('PUT', `/v1/agents/${agent.id}/tools/${connector.id}`, { access: 'write' });

    await openConversation(page, 'Approve E2E');
    await sendWeb(page, 'Salve uma nota [e2e:tool]');
    await expect.poll(async () => (await desktop.api<unknown[]>('GET', '/v1/approvals?status=pending')).length).toBe(1);

    await page
      .getByRole('navigation')
      .getByRole('button', { name: t('navApprovals'), exact: true })
      .click();
    await page.getByRole('button', { name: t('actionApprove'), exact: true }).click();
    await expect
      .poll(async () => {
        const [approved] = await desktop.api<{ outcome: string }[]>('GET', '/v1/approvals?status=approved');
        return approved?.outcome;
      })
      .toBe('completed');
    expect(existsSync(effects)).toBe(true);
    expect(readFileSync(effects, 'utf8').trim().split('\n')).toHaveLength(1);
    await expect(page.getByText(t('webApprovalOutcomeCompleted'), { exact: false }).first()).toBeVisible();

    // A fresh browser load must reconstruct the completed receipt from persisted
    // state, without offering the decision again or replaying the tool.
    const beforeReload = await desktop.api<{ id: string; outcome: string }[]>('GET', '/v1/approvals?status=approved');
    expect(beforeReload).toHaveLength(1);
    const recordedEffects = readFileSync(effects, 'utf8');

    await page.reload();
    await expect(page.getByRole('navigation')).toBeVisible();
    await page
      .getByRole('navigation')
      .getByRole('button', { name: t('navApprovals'), exact: true })
      .click();
    await expect(page.getByText(t('webApprovalOutcomeCompleted'), { exact: false }).first()).toBeVisible();
    await expect(page.getByRole('button', { name: t('actionApprove'), exact: true })).toHaveCount(0);
    const afterReload = await desktop.api<{ id: string; outcome: string }[]>('GET', '/v1/approvals?status=approved');
    expect(afterReload).toEqual(beforeReload);
    expect(readFileSync(effects, 'utf8')).toBe(recordedEffects);
  } finally {
    await web.context.close();
  }
});

test('web: pausar e retomar o plano diário persiste após recarga', async ({ desktop, browser }) => {
  test.setTimeout(120_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  const page = web.page;

  try {
    await pair(page, desktop, web.baseUrl, 'Pause E2E');
    await page.getByLabel(t('routinePrompt')).fill('Rotina pausável do gate');
    await page.getByRole('button', { name: t('webPlanCreate'), exact: true }).click();

    await page.getByRole('button', { name: t('routinePause'), exact: true }).click();
    await expect(page.getByText(t('routinePaused'), { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: t('routineResume'), exact: true })).toBeVisible();

    await page.reload();
    await expect(page.getByRole('navigation')).toBeVisible();
    await expect(page.getByText(t('routinePaused'), { exact: true })).toBeVisible();

    await page.getByRole('button', { name: t('routineResume'), exact: true }).click();
    await expect(page.getByText(t('routineActive'), { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: t('routinePause'), exact: true })).toBeVisible();

    await page.reload();
    await expect(page.getByRole('navigation')).toBeVisible();
    await expect(page.getByText(t('routineActive'), { exact: true })).toBeVisible();
  } finally {
    await web.context.close();
  }
});

test('web: falha do provider exibe estado de erro na conversa e permite recuperar', async ({ desktop, browser }) => {
  test.setTimeout(150_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  const page = web.page;

  try {
    await pair(page, desktop, web.baseUrl, 'Failure Conv E2E');
    await openConversation(page, 'Failure Conv E2E');
    await sendWeb(page, 'Simule falha [e2e:fail]');
    await expect(page.getByText(t('runFailed'), { exact: true })).toBeVisible({ timeout: 60_000 });
    await expect(page.getByText(t('webRunErrorProviderError'), { exact: true })).toBeVisible();

    await sendWeb(page, 'Tente novamente sem falha');
    await expect(page.getByRole('log').getByText(FAKE_REPLY, { exact: true })).toBeVisible({ timeout: 30_000 });
  } finally {
    await web.context.close();
  }
});

test('web: plano diário registra falha e recupera após edição', async ({ desktop, browser }) => {
  test.setTimeout(150_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  const page = web.page;

  try {
    await pair(page, desktop, web.baseUrl, 'Failure Plan E2E');
    await setFuturePlanTime(page, desktop);
    await page.getByLabel(t('routinePrompt')).fill('Plano com falha [e2e:fail]');
    await page.getByRole('button', { name: t('webPlanCreate'), exact: true }).click();
    const runNow = page.getByRole('button', { name: t('webPlanRunNow'), exact: true });
    await expect(runNow).toBeVisible();
    const routine = await getFuturePlan(desktop);
    expect(await listPlanOccurrences(desktop, routine.id)).toHaveLength(0);
    await runNow.click();
    await expectManualOccurrences(desktop, routine.id, ['failed']);

    const history = page.getByRole('region', { name: t('webPlanHistory'), exact: true });
    const rows = history.getByRole('listitem');
    // In English both the error hint and the status label read "failed".
    // The status Badge is the rounded mono span, not the body-text error hint.
    const statuses = rows.locator('span.rounded-full.font-mono');
    await expect(rows).toHaveCount(1, { timeout: 30_000 });
    await expect(statuses).toHaveText([t('webPlanStateFailed')], { timeout: 60_000 });
    await expect(statuses).toBeVisible();
    await expect(rows.locator('span.font-body')).toHaveText([t('webPlanFailedHint')]);
    await expect(rows.locator('span.font-body')).toBeVisible();

    await page.getByRole('button', { name: t('webPlanEdit'), exact: true }).click();
    await page.getByLabel(t('routinePrompt')).fill('Plano recuperado');
    await page.getByRole('button', { name: t('webPlanSaveChanges'), exact: true }).click();
    await expect(runNow).toBeVisible();
    expect((await getFuturePlan(desktop)).id).toBe(routine.id);
    await runNow.click();

    await expect(page.getByText(FAKE_REPLY, { exact: true })).toBeVisible({ timeout: 35_000 });
    await expectManualOccurrences(desktop, routine.id, ['failed', 'done']);
    await expect(rows).toHaveCount(2, { timeout: 30_000 });
    await expect(statuses).toHaveText([t('webPlanStateFailed'), t('webPlanStateDone')], { timeout: 30_000 });
    // The history and API both list occurrences in scheduled order. With exactly
    // two rows, assert the badge and hint of each row rather than picking a match.
    const failedRow = rows.nth(0);
    const doneRow = rows.nth(1);
    await expect(failedRow.locator('span.rounded-full.font-mono')).toHaveText(t('webPlanStateFailed'));
    await expect(failedRow.locator('span.rounded-full.font-mono')).toBeVisible();
    await expect(failedRow.locator('span.font-body')).toHaveText(t('webPlanFailedHint'));
    await expect(failedRow.locator('span.font-body')).toBeVisible();
    await expect(doneRow.locator('span.rounded-full.font-mono')).toHaveText(t('webPlanStateDone'));
    await expect(doneRow.locator('span.rounded-full.font-mono')).toBeVisible();
    await expect(doneRow.locator('span.font-body')).toHaveCount(0);
  } finally {
    await web.context.close();
  }
});
