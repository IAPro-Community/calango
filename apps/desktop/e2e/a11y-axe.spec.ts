// Auditoria automatizada de acessibilidade (issue #48) nas telas do Electron com axe-core
// (WCAG 2.0/2.1 A e AA), no tema escuro. Não substitui o teste com leitor de tela real
// (NVDA, Narrador, VoiceOver, Orca). `forced-colors` emulado e zoom de 200% estão em a11y-display.spec.ts;
// o alto contraste do Windows real segue para revisão manual.
// O axe é injetado na página: o AxeBuilder do Playwright tenta abrir nova página, o que o Electron não suporta.
import { readFileSync } from 'node:fs';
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
  ['devices', 'navDevices'],
] as const;

const WCAG_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];
const AXE_SOURCE = readFileSync(require.resolve('axe-core/axe.min.js'), 'utf8');

type AxeViolation = { id: string; help: string; nodes: unknown[] };

test('a11y axe: telas Electron sem violações WCAG A/AA no tema escuro', async ({ desktop }) => {
  const { page } = desktop;
  await onboard(page);
  await page.getByRole('button', { name: t('navSettings'), exact: true }).click();
  await page.getByRole('combobox', { name: t('settingsTheme') }).selectOption('dark');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  // A CSP do renderer bloqueia <script> inline (addScriptTag); evaluate usa o protocolo e não é bloqueado.
  await page.evaluate(AXE_SOURCE);

  for (const [slug, key] of screens) {
    await page.getByRole('button', { name: t(key), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible();
    if (slug === 'tasks') {
      // Quadro com uma tarefa e os detalhes abertos: vazio, ele não mostra as linhas.
      await page.getByLabel(t('taskName'), { exact: true }).fill('Revisar contrato');
      await page.getByRole('button', { name: t('taskCreateSubmit'), exact: true }).click();
      await page.getByRole('listitem').getByText('Revisar contrato').click();
      await expect(page.getByText('task.created')).toBeVisible();
    }
    const violations = await page.evaluate(async (tags: string[]) => {
      const axe = (
        window as unknown as {
          axe: { run: (context: Document, options: object) => Promise<{ violations: AxeViolation[] }> };
        }
      ).axe;
      const result = await axe.run(document, { runOnly: { type: 'tag', values: tags } });
      return result.violations.map((violation) => ({
        id: violation.id,
        help: violation.help,
        nodes: violation.nodes.length,
      }));
    }, WCAG_TAGS);
    const summary = violations.map((v) => `${v.id} (${v.nodes}): ${v.help}`);
    expect(summary, `${slug}: violações axe`).toEqual([]);
  }
});
