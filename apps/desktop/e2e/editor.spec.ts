// Editor de arquivos do worktree (#85) com o Monaco real empacotado e o daemon. O Monaco só
// inicia o worker sob demanda; o teste exige que nada tenha sido barrado pela CSP.
import { execFileSync } from 'node:child_process';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { expect, t, test } from './app';

test('edita e salva um arquivo do worktree sem alterar outros bytes', async ({ desktop }) => {
  const { page } = desktop;
  await expect(page.getByRole('heading', { name: t('navAgents') })).toBeVisible();
  const repo = path.join(path.dirname(desktop.fakeCodexHome), 'repo');
  mkdirSync(repo);
  const git = (...args: string[]) =>
    execFileSync('git', ['-C', repo, '-c', 'user.name=e2e', '-c', 'user.email=e2e@localhost', ...args]);
  git('init', '-q', '-b', 'main');
  writeFileSync(path.join(repo, 'notas.md'), 'olá\r\nação\r\n');
  writeFileSync(path.join(repo, 'latin1.txt'), Buffer.from([0x61, 0xe7, 0xe3, 0x6f]));
  git('add', '.');
  git('commit', '-q', '-m', 'inicial');

  const workerProblems: string[] = [];
  page.on('console', (message) => {
    if (/worker|Content Security Policy/i.test(message.text())) workerProblems.push(message.text());
  });

  const project = await desktop.api<{ id: string }>('POST', '/v1/ade/projects', { name: 'E2E', repo_path: repo });
  const worktree = await desktop.api<{ path: string }>('POST', '/v1/ade/worktrees', {
    project_id: project.id,
    name: 'editor',
  });
  await page.getByRole('button', { name: t('navProjects'), exact: true }).click();
  await page.getByRole('button', { name: t('editorFiles'), exact: true }).click();
  await page.getByRole('button', { name: 'notas.md', exact: true }).click();

  const save = page.getByRole('button', { name: t('fileSave'), exact: true });
  await expect(page.locator('.monaco-editor .view-lines')).toContainText('ação');
  await expect(save).toBeDisabled();
  await page.locator('.monaco-editor .view-lines').click();
  await page.keyboard.press('Control+End');
  await page.keyboard.type('fim');
  await expect(save).toBeEnabled();
  await save.click();
  await expect(save).toBeDisabled();
  expect(readFileSync(path.join(worktree.path, 'notas.md'), 'utf8')).toBe('olá\r\nação\r\nfim');
  expect(workerProblems).toEqual([]);

  // Um arquivo que perderia bytes não abre no editor e continua igual em disco.
  await page.getByRole('button', { name: 'latin1.txt', exact: true }).click();
  await expect(page.getByText(`latin1.txt: ${t('editorNotText')}`)).toBeVisible();
  await expect(page.locator('.monaco-editor')).toHaveCount(0);
  expect([...readFileSync(path.join(worktree.path, 'latin1.txt'))]).toEqual([0x61, 0xe7, 0xe3, 0x6f]);
});

// Diferente do caso acima: aqui a pessoa continua digitando enquanto o salvamento está em
// andamento. O texto novo fica pendente no editor e entra no salvamento seguinte.
test('o que é digitado durante o salvamento continua pendente', async ({ desktop }) => {
  const { page } = desktop;
  await expect(page.getByRole('heading', { name: t('navAgents') })).toBeVisible();
  const repo = path.join(path.dirname(desktop.fakeCodexHome), 'repo');
  mkdirSync(repo);
  const git = (...args: string[]) =>
    execFileSync('git', ['-C', repo, '-c', 'user.name=e2e', '-c', 'user.email=e2e@localhost', ...args]);
  git('init', '-q', '-b', 'main');
  writeFileSync(path.join(repo, 'notas.md'), 'olá\n');
  git('add', '.');
  git('commit', '-q', '-m', 'inicial');
  const project = await desktop.api<{ id: string }>('POST', '/v1/ade/projects', { name: 'E2E', repo_path: repo });
  const worktree = await desktop.api<{ path: string }>('POST', '/v1/ade/worktrees', {
    project_id: project.id,
    name: 'editor',
  });
  const onDisk = () => readFileSync(path.join(worktree.path, 'notas.md'), 'utf8');
  let release = () => {};
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route('**/v1/ade/worktrees/*/file', async (route) => {
    if (route.request().method() === 'PUT') await held;
    await route.continue();
  });

  await page.getByRole('button', { name: t('navProjects'), exact: true }).click();
  await page.getByRole('button', { name: t('editorFiles'), exact: true }).click();
  await page.getByRole('button', { name: 'notas.md', exact: true }).click();
  const save = page.getByRole('button', { name: t('fileSave'), exact: true });
  const lines = page.locator('.monaco-editor .view-lines');
  await lines.click();
  await page.keyboard.press('Control+End');
  await page.keyboard.type('f');
  await save.click();
  await lines.click();
  await page.keyboard.press('Control+End');
  await page.keyboard.type('im');
  await expect(lines).toContainText('fim');
  expect(onDisk()).toBe('olá\n');
  release();
  await expect.poll(onDisk).toBe('olá\nf');
  await expect(save).toBeEnabled();
  await save.click();
  await expect.poll(onDisk).toBe('olá\nfim');
  await expect(save).toBeDisabled();
});
