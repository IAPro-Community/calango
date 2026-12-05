// Auditoria automatizada de acessibilidade (issue #48) nas telas do Electron: axe-core
// (WCAG 2.0/2.1 A e AA) e reflow em 320 px (equivale a zoom de 400%). `forced-colors` fica fora: exige revisão manual.
// Não substitui o teste com leitor de tela real (NVDA, Narrador, VoiceOver, Orca).
import AxeBuilder from '@axe-core/playwright';
import { expect, onboard, t, test } from './app';

const screens = [
  ['conversations', 'navConversations'],
  ['approvals', 'navApprovals'],
  ['routines', 'navRoutines'],
  ['agents', 'navAgents'],
  ['skills', 'navSkills'],
  ['usage', 'navUsage'],
  ['audit', 'navAudit'],
  ['settings', 'navSettings'],
  ['devices', 'navDevices'],
] as const;

const WCAG_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];

test('a11y axe: telas Electron sem violações WCAG A/AA no tema escuro', async ({ desktop }) => {
  const { page } = desktop;
  await onboard(page);
  await page.getByRole('button', { name: t('navSettings'), exact: true }).click();
  await page.getByRole('combobox', { name: t('settingsTheme') }).selectOption('dark');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');

  for (const [slug, key] of screens) {
    await page.getByRole('button', { name: t(key), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible();
    const results = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
    const summary = results.violations.map((v) => `${v.id} (${v.nodes.length}): ${v.help}`);
    expect(summary, `${slug}: violações axe`).toEqual([]);
  }
});

test('a11y reflow: telas sem rolagem horizontal em 320 px', async ({ desktop }) => {
  const { page } = desktop;
  await onboard(page);
  await page.setViewportSize({ width: 320, height: 800 });

  for (const [slug, key] of screens) {
    await page.getByRole('button', { name: t(key), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible();
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow, `${slug}: rolagem horizontal em 320 px`).toBeLessThanOrEqual(0);
  }
});
