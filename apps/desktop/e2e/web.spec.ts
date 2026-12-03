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

async function assertResponsiveNavigation(page: Page, width: number) {
  const navigation = page.getByRole('navigation', { name: t('webNavLabel'), exact: true });
  const metrics = await navigation.evaluate((element) => {
    const list = element.querySelector('ul');
    const main = document.querySelector('main');
    if (list === null || main === null) throw new Error('navigation list or main content is missing');

    const navRect = element.getBoundingClientRect();
    const mainRect = main.getBoundingClientRect();
    const items = Array.from(list.children, (item) => {
      const rect = item.getBoundingClientRect();
      return { left: rect.left, right: rect.right, top: rect.top, bottom: rect.bottom, width: rect.width };
    });
    return {
      documentWidth: document.documentElement.scrollWidth,
      navLeft: navRect.left,
      navRight: navRect.right,
      navTop: navRect.top,
      navBottom: navRect.bottom,
      listClientWidth: list.clientWidth,
      listScrollWidth: list.scrollWidth,
      mainTop: mainRect.top,
      items,
    };
  });

  expect(metrics.documentWidth, JSON.stringify(metrics)).toBeLessThanOrEqual(width);
  expect(metrics.listScrollWidth, JSON.stringify(metrics)).toBeLessThanOrEqual(metrics.listClientWidth);
  expect(metrics.items).toHaveLength(3);
  for (const [index, item] of metrics.items.entries()) {
    expect(item.width, `nav item ${index} has width`).toBeGreaterThan(0);
    expect(item.left, `nav item ${index} left edge`).toBeGreaterThanOrEqual(metrics.navLeft - 1);
    expect(item.right, `nav item ${index} right edge`).toBeLessThanOrEqual(metrics.navRight + 1);
    expect(item.top, `nav item ${index} top edge`).toBeGreaterThanOrEqual(metrics.navTop - 1);
    expect(item.bottom, `nav item ${index} bottom edge`).toBeLessThanOrEqual(metrics.navBottom + 1);
  }

  if (width < 1024) {
    expect(metrics.mainTop, `main follows navigation at ${width}px`).toBeGreaterThanOrEqual(metrics.navBottom);
  }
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
        await assertResponsiveNavigation(page, width);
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
        await assertResponsiveNavigation(page, width);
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
