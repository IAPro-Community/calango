import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { fakeClient, tr } from '../test/fakes';

// Monaco needs a layout engine jsdom does not provide. The editor component is
// covered by its own contract in the packaged app; here a textarea stands in
// with the same value/onChange/onSave props so the screen integration is real.
vi.mock('./FileEditor', () => ({
  languageOf: () => 'plaintext',
  FileEditor: ({
    path,
    value,
    t,
    dirty,
    saving,
    onSave,
    onReload,
    onChange,
  }: {
    path: string;
    value: string;
    t: (k: string) => string;
    dirty: boolean;
    saving: boolean;
    onSave: (snapshot: string) => void;
    onReload: () => void;
    onChange: (v: string) => void;
  }) => (
    <div>
      <span data-testid="editor-path">
        {path}
        {dirty ? ' *' : ''}
      </span>
      <textarea aria-label="editor" value={value} onChange={(e) => onChange(e.target.value)} />
      <button type="button" onClick={onReload}>
        {t('fileReload')}
      </button>
      <button type="button" onClick={() => onSave(value)} disabled={!dirty || saving}>
        {t('fileSave')}
      </button>
    </div>
  ),
}));

import { ProjectsScreen } from './ProjectsScreen';

const t = tr('en');

const at = '2026-12-21T12:00:00Z';
const project = {
  id: 'proj-1',
  name: 'Repo',
  repo_path: '/work/repo',
  default_base: 'main',
  created_at: at,
  updated_at: at,
};
const worktree = {
  id: 'wt-1',
  project_id: 'proj-1',
  task_id: 't1',
  branch: 'calango/t1/editor',
  path: '/data/worktrees/proj-1/editor',
  base_commit: 'abc123',
  state: 'active' as const,
  created_at: at,
  updated_at: at,
};

describe('ProjectsScreen', () => {
  afterEach(() => vi.restoreAllMocks());

  it('mostra vazio e cria worktree para um projeto autorizado', async () => {
    const user = userEvent.setup();
    let worktrees: (typeof worktree)[] = [];
    const client = fakeClient({
      listADEProjects: async () => [project],
      listADEWorktrees: async () => worktrees,
      createADEWorktree: async (input) => {
        worktrees = [worktree];
        return { ...worktree, name: input.name };
      },
    });
    render(<ProjectsScreen client={client} t={t} />);

    expect(await screen.findByText(t('worktreeEmpty'))).toBeInTheDocument();
    // Project and worktree forms both label "Name" in English; the worktree form is last.
    const nameInputs = screen.getAllByLabelText(t('worktreeName'));
    const worktreeName = nameInputs[nameInputs.length - 1];
    if (worktreeName === undefined) throw new Error('worktree name input missing');
    await user.type(worktreeName, 'Editor');
    await user.click(screen.getByRole('button', { name: t('worktreeSubmit') }));

    expect(client.createADEWorktree).toHaveBeenCalledWith({ project_id: 'proj-1', task_id: undefined, name: 'Editor' });
    expect(await screen.findByText(worktree.branch)).toBeInTheDocument();
  });

  it('abre a árvore do worktree, lê e salva o arquivo com o conteúdo esperado', async () => {
    const user = userEvent.setup();
    const client = fakeClient({
      listADEProjects: async () => [project],
      listADEWorktrees: async () => [worktree],
      listADEFiles: async () => [{ path: 'README.md', dir: false, size: 3 }],
      readADEFile: async () => ({ path: 'README.md', content: 'aGkK' }),
      writeADEFile: async () => undefined,
    });
    render(<ProjectsScreen client={client} t={t} />);

    await user.click(await screen.findByRole('button', { name: t('editorFiles') }));
    await user.click(await screen.findByRole('button', { name: 'README.md' }));
    expect(client.readADEFile).toHaveBeenCalledWith('wt-1', 'README.md');
    // The editor shows the decoded file; editing marks it dirty and saving writes
    // back with the content that was loaded as the guard.
    const editor = await screen.findByLabelText('editor');
    expect(editor).toHaveValue('hi\n');
    expect(screen.getByRole('button', { name: t('fileSave') })).toBeDisabled();
    await user.clear(editor);
    await user.type(editor, 'bye');
    await user.click(screen.getByRole('button', { name: t('fileSave') }));
    expect(client.writeADEFile).toHaveBeenCalledWith('wt-1', { path: 'README.md', expected: 'aGkK', content: 'Ynll' });
    expect(screen.getByTestId('editor-path').textContent).not.toContain('*');
  });

  it('mostra o conflito de recarga quando o arquivo mudou', async () => {
    const user = userEvent.setup();
    const client = fakeClient({
      listADEProjects: async () => [project],
      listADEWorktrees: async () => [worktree],
      listADEFiles: async () => [{ path: 'README.md', dir: false, size: 3 }],
      readADEFile: async () => ({ path: 'README.md', content: 'aGkK' }),
      writeADEFile: async () => {
        throw new Error('conflict: file changed since it was loaded');
      },
    });
    render(<ProjectsScreen client={client} t={t} />);
    await user.click(await screen.findByRole('button', { name: t('editorFiles') }));
    await user.click(await screen.findByRole('button', { name: 'README.md' }));
    const editor = await screen.findByLabelText('editor');
    await user.clear(editor);
    await user.type(editor, 'outro');
    await user.click(screen.getByRole('button', { name: t('fileSave') }));
    expect(await screen.findByText(`README.md: ${t('editorReloadConflict')}`)).toBeInTheDocument();
    expect(client.writeADEFile).toHaveBeenCalledWith('wt-1', {
      path: 'README.md',
      expected: 'aGkK',
      content: 'b3V0cm8=',
    });
    const items = await screen.findAllByText(/calango\/t1\/editor/);
    const item = items.map((el) => el.closest('li')).find((el): el is HTMLLIElement => el !== null);
    if (item === undefined) throw new Error('worktree row missing');
    expect(within(item).getByText(worktree.branch)).toBeInTheDocument();
  });

  const files = [
    { path: 'a.txt', dir: false, size: 1 },
    { path: 'b.txt', dir: false, size: 1 },
  ];

  it('ignora a leitura atrasada de um arquivo quando outro já foi aberto', async () => {
    const user = userEvent.setup();
    let answerA: (file: { path: string; content: string }) => void = () => undefined;
    const client = fakeClient({
      listADEProjects: async () => [project],
      listADEWorktrees: async () => [worktree],
      listADEFiles: async () => files,
      readADEFile: (_id, path) =>
        path === 'a.txt'
          ? new Promise((resolve) => {
              answerA = resolve;
            })
          : Promise.resolve({ path, content: 'Qg==' }),
    });
    render(<ProjectsScreen client={client} t={t} />);
    await user.click(await screen.findByRole('button', { name: t('editorFiles') }));
    await user.click(await screen.findByRole('button', { name: 'a.txt' }));
    await user.click(screen.getByRole('button', { name: 'b.txt' }));
    expect(await screen.findByLabelText('editor')).toHaveValue('B');
    await act(async () => answerA({ path: 'a.txt', content: 'QQ==' }));
    expect(screen.getByLabelText('editor')).toHaveValue('B');
    expect(screen.getByTestId('editor-path')).toHaveTextContent('b.txt');
  });

  it('não abre para edição um arquivo que perderia bytes', async () => {
    const user = userEvent.setup();
    const client = fakeClient({
      listADEProjects: async () => [project],
      listADEWorktrees: async () => [worktree],
      listADEFiles: async () => files,
      readADEFile: async (_id, path) => ({ path, content: Buffer.from([0x61, 0xff]).toString('base64') }),
    });
    render(<ProjectsScreen client={client} t={t} />);
    await user.click(await screen.findByRole('button', { name: t('editorFiles') }));
    await user.click(await screen.findByRole('button', { name: 'a.txt' }));
    expect(await screen.findByText(`a.txt: ${t('editorNotText')}`)).toBeInTheDocument();
    expect(screen.queryByLabelText('editor')).not.toBeInTheDocument();
  });

  it('pede confirmação antes de trocar de arquivo com alterações não salvas', async () => {
    const user = userEvent.setup();
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    const client = fakeClient({
      listADEProjects: async () => [project],
      listADEWorktrees: async () => [worktree],
      listADEFiles: async () => files,
      readADEFile: async (_id, path) => ({ path, content: path === 'a.txt' ? 'QQ==' : 'Qg==' }),
    });
    render(<ProjectsScreen client={client} t={t} />);
    await user.click(await screen.findByRole('button', { name: t('editorFiles') }));
    await user.click(await screen.findByRole('button', { name: 'a.txt' }));
    await user.type(await screen.findByLabelText('editor'), 'x');
    await user.click(screen.getByRole('button', { name: 'b.txt' }));
    expect(confirm).toHaveBeenCalledWith(t('editorDiscardConfirm'));
    expect(screen.getByLabelText('editor')).toHaveValue('Ax');
    confirm.mockReturnValue(true);
    await user.click(screen.getByRole('button', { name: 'b.txt' }));
    await waitFor(() => expect(screen.getByLabelText('editor')).toHaveValue('B'));
  });
});
