// Browser E2E against the real embedded Web UI and daemon. The desktop fixture
// supplies a disposable profile, fake Codex and the privileged setup API.
import { mkdirSync, readFileSync, existsSync } from 'node:fs';
import path from 'node:path';
import type { Browser, Page } from '@playwright/test';
import { expect, FAKE_REPLY, fixturesDir, onboard, t, test, type Desktop } from './app';

async function webContext(browser: Browser, desktop: Desktop) {
  const { baseUrl } = await desktop.page.evaluate(() => window.calango.getConnection());
  const context = await browser.newContext({ locale: 'en-US', viewport: { width: 1440, height: 900 } });
  return { baseUrl, context, page: await context.newPage() };
}

async function pair(page: Page, desktop: Desktop, baseUrl: string, name: string) {
  const { code } = await desktop.api<{ code: string }>('POST', '/v1/pairing-codes', { scope: 'full' });
  await page.goto(`${baseUrl}/web/`);
  await page.getByLabel(t('webLoginCodeLabel')).fill(code);
  await page.getByLabel(t('webLoginDeviceName')).fill(name);
  await page.getByRole('button', { name: t('webLoginSubmit') }).click();
  await expect(page.getByRole('navigation')).toBeVisible();
  return code;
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

test('web: pareamento, cookie, CSRF, privilégio e revogação isolada', async ({ desktop, browser }) => {
  await onboard(desktop.page);
  const first = await webContext(browser, desktop);
  const second = await webContext(browser, desktop);
  try {
    await first.page.goto(`${first.baseUrl}/web/`);
    await first.page.getByLabel(t('webLoginCodeLabel')).fill('!!!!!!!!');
    await first.page.getByRole('button', { name: t('webLoginSubmit') }).click();
    await expect(first.page.getByRole('alert')).toBeVisible();

    const code = await pair(first.page, desktop, first.baseUrl, 'Browser A E2E');
    await second.page.goto(`${second.baseUrl}/web/`);
    await second.page.getByLabel(t('webLoginCodeLabel')).fill(code);
    await second.page.getByRole('button', { name: t('webLoginSubmit') }).click();
    await expect(second.page.getByRole('alert')).toBeVisible();
    expect((await second.context.request.get(`${second.baseUrl}/v1/agents`)).status()).toBe(401);

    await pair(second.page, desktop, second.baseUrl, 'Browser B E2E');
    const cookie = (await first.context.cookies()).find((item) => item.name === 'calango_web_session');
    expect(cookie).toMatchObject({ httpOnly: true, sameSite: 'Strict' });
    expect(await first.page.evaluate(() => document.cookie)).not.toContain('calango_web_session');
    const session = await first.context.request.get(`${first.baseUrl}/v1/web/session`);
    expect(session.ok()).toBe(true);
    const { csrf_token: csrf, device_id: id } = (await session.json()) as {
      csrf_token: string;
      device_id: string;
    };
    expect(csrf).toBeTruthy();
    const origin = new URL(first.baseUrl).origin;
    expect(
      (
        await first.context.request.post(`${first.baseUrl}/v1/routines`, { data: {}, headers: { Origin: origin } })
      ).status(),
    ).toBe(403);
    expect(
      (
        await first.context.request.post(`${first.baseUrl}/v1/agents`, {
          data: {},
          headers: { Origin: origin, 'X-CSRF-Token': csrf },
        })
      ).status(),
    ).toBe(403);
    expect(
      (
        await first.context.request.get(`${first.baseUrl}/v1/agents`, {
          headers: { Origin: 'https://untrusted.example' },
        })
      ).status(),
    ).toBe(403);
    await desktop.api('DELETE', `/v1/devices/${id}`);
    expect((await first.context.request.get(`${first.baseUrl}/v1/agents`)).status()).toBe(401);
    expect((await second.context.request.get(`${second.baseUrl}/v1/agents`)).status()).toBe(200);
  } finally {
    await first.context.close();
    await second.context.close();
  }
});

test('web: rotina diária, conversa, aprovação e evidências responsivas', async ({ desktop, browser }, testInfo) => {
  test.setTimeout(120_000);
  await onboard(desktop.page);
  const web = await webContext(browser, desktop);
  try {
    await pair(web.page, desktop, web.baseUrl, 'Browser journey E2E');
    const page = web.page;
    await page.getByLabel(t('routinePrompt')).fill('Planejar o dia E2E');
    await page.getByRole('button', { name: t('webPlanCreate'), exact: true }).click();
    await page.getByRole('button', { name: t('routinePause'), exact: true }).click();
    await expect(page.getByRole('button', { name: t('routineResume'), exact: true })).toBeVisible();
    await page.getByRole('button', { name: t('routineResume'), exact: true }).click();
    await page.getByRole('button', { name: t('webPlanRunNow'), exact: true }).click();
    await expect(page.getByText(FAKE_REPLY, { exact: true })).toBeVisible({ timeout: 35_000 });

    for (const [theme, label] of [
      ['dark', t('settingsThemeDark')],
      ['light', t('settingsThemeLight')],
    ] as const) {
      await page.getByRole('button', { name: label, exact: true }).click();
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
      for (const width of [320, 390, 768, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
        const navMetrics = await page
          .getByRole('navigation')
          .locator('ul')
          .evaluate((nav) => ({
            clientWidth: nav.clientWidth,
            scrollWidth: nav.scrollWidth,
            items: Array.from(nav.children, (item) => {
              const rect = item.getBoundingClientRect();
              return { left: Math.round(rect.left), right: Math.round(rect.right), width: Math.round(rect.width) };
            }),
          }));
        expect(navMetrics.scrollWidth, JSON.stringify(navMetrics)).toBeLessThanOrEqual(navMetrics.clientWidth);
        await page.screenshot({ path: testInfo.outputPath(`web-${theme}-${width}.png`), fullPage: true });
      }
    }

    await openConversation(page, 'Browser E2E');
    for (const [theme, label] of [
      ['dark', t('settingsThemeDark')],
      ['light', t('settingsThemeLight')],
    ] as const) {
      await page.getByRole('button', { name: label, exact: true }).click();
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
      for (const width of [320, 390, 768, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
        const navMetrics = await page
          .getByRole('navigation')
          .locator('ul')
          .evaluate((nav) => ({
            clientWidth: nav.clientWidth,
            scrollWidth: nav.scrollWidth,
            items: Array.from(nav.children, (item) => {
              const rect = item.getBoundingClientRect();
              return { left: Math.round(rect.left), right: Math.round(rect.right), width: Math.round(rect.width) };
            }),
          }));
        expect(navMetrics.scrollWidth, JSON.stringify(navMetrics)).toBeLessThanOrEqual(navMetrics.clientWidth);
        await page.screenshot({ path: testInfo.outputPath(`web-conversations-${theme}-${width}.png`), fullPage: true });
      }
    }

    await sendWeb(page, 'Hello from the browser');
    await expect(page.getByRole('log').getByText(FAKE_REPLY, { exact: true })).toBeVisible({ timeout: 30_000 });

    const effects = testInfo.outputPath('web-connector-effects.txt');
    mkdirSync(path.dirname(effects), { recursive: true });
    const [agent] = await desktop.api<{ id: string }[]>('GET', '/v1/agents');
    const connector = await desktop.api<{ id: string }>('POST', '/v1/connectors', {
      name: 'notas',
      transport: 'stdio',
      command: process.execPath,
      args: [path.join(fixturesDir, 'fake-mcp.mjs'), effects],
    });
    await desktop.api('PUT', `/v1/agents/${agent.id}/tools/${connector.id}`, { access: 'write' });
    await sendWeb(page, 'Salve uma nota [e2e:tool]');
    await expect.poll(async () => (await desktop.api<unknown[]>('GET', '/v1/approvals?status=pending')).length).toBe(1);
    expect(existsSync(effects)).toBe(false);
    await page
      .getByRole('navigation')
      .getByRole('button', { name: t('navApprovals'), exact: true })
      .click();
    await page.getByRole('button', { name: t('actionApprove'), exact: true }).click();
    await expect
      .poll(async () => {
        const [receipt] = await desktop.api<{ outcome: string }[]>('GET', '/v1/approvals?status=approved');
        return receipt?.outcome;
      })
      .toBe('completed');
    expect(readFileSync(effects, 'utf8')).toBe('nota do teste E2E\n');
    await expect(page.getByText(t('webApprovalReceipt'), { exact: false }).first()).toBeVisible();
  } finally {
    await web.context.close();
  }
});
