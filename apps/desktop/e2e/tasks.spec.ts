// Quadro de tarefas (#207) contra o daemon real: criar, abrir, concluir e reencontrar após
// recarregar, nos dois temas e na largura mínima da janela (960).
import { expect, onboard, t, test } from './app';

test('tarefas: criar, concluir e reabrir a tela sem perder o estado', async ({ desktop }, testInfo) => {
  const { page } = desktop;
  await onboard(page);
  const openBoard = () => page.getByRole('button', { name: t('navTasks'), exact: true }).click();
  await openBoard();
  const title = page.getByLabel(t('taskName'), { exact: true });
  for (const name of ['Revisar contrato', 'Título bem comprido '.repeat(9).trim()]) {
    await title.fill(name);
    await page.getByRole('button', { name: t('taskCreateSubmit'), exact: true }).click();
    await expect(page.getByRole('listitem').filter({ hasText: name })).toBeVisible();
    await expect(title).toHaveValue('');
  }
  const row = page.getByRole('listitem').filter({ hasText: 'Revisar contrato' });
  await row.getByText('Revisar contrato').click();
  await expect(page.getByText('task.created')).toBeVisible();
  await expect(page.getByText(t('taskRunsEmpty'))).toBeVisible();
  await row.getByRole('button', { name: t('taskFinish'), exact: true }).click();
  await expect(page.getByText('task.updated')).toBeVisible();

  for (const theme of ['dark', 'light']) {
    await page.getByRole('button', { name: t('navSettings'), exact: true }).click();
    await page.getByRole('combobox', { name: t('settingsTheme') }).selectOption(theme);
    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
    await openBoard();
    // Só a tarefa aberta oferece concluir; a concluída fica na coluna dela.
    await expect(row).toBeVisible();
    await expect(row.getByRole('button', { name: t('taskFinish'), exact: true })).toHaveCount(0);
    await expect(row.getByRole('button', { name: t('taskCancel'), exact: true })).toBeVisible();
    const done = page.getByRole('region', { name: t('taskDone'), exact: true });
    await expect(done.getByRole('listitem')).toHaveText(/Revisar contrato/);
    await page.getByText('Revisar contrato').click();
    await expect(page.getByText('task.updated')).toBeVisible();
    for (const width of [960, 1280]) {
      await page.setViewportSize({ width, height: 800 });
      const extra = await page.evaluate(() => {
        const main = document.querySelector('main');
        return [document.documentElement, main].map((el) => (el ? el.scrollWidth - el.clientWidth : 0));
      });
      expect(extra, `${theme} ${width}`).toEqual([0, 0]);
      await page.screenshot({
        path: testInfo.outputPath(`desktop-tasks-${theme}-${width}.png`),
        fullPage: true,
        animations: 'disabled',
      });
    }
  }
});
