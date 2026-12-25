// Inspeção visual das telas do Electron nos dois temas. As capturas são evidência de revisão,
// não baseline aprovada; o teste também guarda regressão de overflow horizontal da página.
import { expect, onboard, t, test } from './app';

const screens = [
  ['conversations', 'navConversations'],
  ['approvals', 'navApprovals'],
  ['routines', 'navRoutines'],
  ['tasks', 'navTasks'],
  ['agents', 'navAgents'],
  ['skills', 'navSkills'],
  ['usage', 'navUsage'],
  ['audit', 'navAudit'],
  ['settings', 'navSettings'],
  ['terminal', 'navTerminal'],
  ['browser', 'navBrowser'],
  ['devices', 'navDevices'],
] as const;

test('visual audit: telas Electron sem overflow horizontal em dark e solar', async ({ desktop }, testInfo) => {
  const { page } = desktop;
  await onboard(page);
  await page.getByRole('button', { name: t('navSettings'), exact: true }).click();
  await page.getByRole('combobox', { name: t('settingsTheme') }).selectOption('dark');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');

  for (const [theme, value] of [
    ['dark', 'dark'],
    ['light', 'light'],
  ] as const) {
    if (theme === 'light') {
      await page.getByRole('button', { name: t('navSettings'), exact: true }).click();
      await page.getByRole('combobox', { name: t('settingsTheme') }).selectOption(value);
    }
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme);

    for (const [slug, key] of screens) {
      await page.getByRole('button', { name: t(key), exact: true }).click();
      await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible();
      const layout = await page.evaluate(() => ({
        viewport: document.documentElement.clientWidth,
        page: document.documentElement.scrollWidth,
        main: document.querySelector('main')?.scrollWidth ?? 0,
        mainViewport: document.querySelector('main')?.clientWidth ?? 0,
      }));
      expect(layout.page, `${slug}/${theme}: página ${JSON.stringify(layout)}`).toBeLessThanOrEqual(layout.viewport);
      expect(layout.main, `${slug}/${theme}: conteúdo ${JSON.stringify(layout)}`).toBeLessThanOrEqual(
        layout.mainViewport,
      );
      await page.screenshot({
        path: testInfo.outputPath(`desktop-${slug}-${theme}.png`),
        fullPage: true,
        animations: 'disabled',
      });
    }
  }
});
