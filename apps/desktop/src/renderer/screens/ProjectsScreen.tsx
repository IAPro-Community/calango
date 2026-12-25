import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import type { ADEProject, ADETreeEntry, ADEWorktree, ADEWorktreeDiff } from '@calango/sdk-ts';
import { usePoll } from '../usePoll';
import type { ScreenProps } from './props';
import { Button, Card, Field, Input, PageHeader, Select } from '@';
import { decodeEditableText, textToBase64 } from '../fileText';
import { FileEditor } from './FileEditor';

// Projects screen (#82) and task worktrees (#83). A project is a repository
// directory explicitly authorized by the owner; worktrees are isolated branches
// the daemon creates and removes through the shared git operations.
export function ProjectsScreen({ client, t }: ScreenProps) {
  const load = useCallback(async () => {
    const [projects, worktrees] = await Promise.all([client.listADEProjects(), client.listADEWorktrees()]);
    return { projects, worktrees };
  }, [client]);
  const { data, error, refresh } = usePoll(load, 10_000);
  const [actionError, setActionError] = useState<string | null>(null);
  const [diff, setDiff] = useState<{ worktree: ADEWorktree; data: ADEWorktreeDiff } | null>(null);
  const [selectedWorktree, setSelectedWorktree] = useState<ADEWorktree | null>(null);

  const projects = data?.projects ?? [];
  const worktrees = data?.worktrees ?? [];

  async function run(action: () => Promise<void>) {
    setActionError(null);
    try {
      await action();
      refresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    }
  }

  return (
    <section className="flex flex-col gap-md" aria-busy={data === null && error === null}>
      <PageHeader title={t('navProjects')} />
      <p className="muted">{t('projectsIntro')}</p>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {actionError && (
        <p className="error" role="alert">
          {actionError}
        </p>
      )}
      <div className="grid grid-cols-[repeat(auto-fit,minmax(320px,1fr))] items-start gap-md">
        <Card title={t('projectCreate')}>
          <ProjectForm client={client} t={t} onCreated={refresh} />
        </Card>
        <Card>
          {projects.length === 0 ? (
            <p className="muted">{t('projectEmpty')}</p>
          ) : (
            <ul className="list">
              {projects.map((project) => (
                <li key={project.id}>
                  <div>
                    <strong>{project.name}</strong>
                    <div className="muted break-all">{project.repo_path}</div>
                    {project.default_base && (
                      <div className="muted">
                        {t('projectBase')}: {project.default_base}
                      </div>
                    )}
                  </div>
                  <Button variant="ghost" onClick={() => void run(() => client.deleteADEProject(project.id))}>
                    {t('projectDelete')}
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
      <Card title={t('worktreeCreate')}>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(280px,1fr))] items-start gap-md">
          <WorktreeForm client={client} t={t} projects={projects} onCreated={refresh} />
          <div>
            {worktrees.length === 0 ? (
              <p className="muted">{t('worktreeEmpty')}</p>
            ) : (
              <ul className="list">
                {worktrees.map((wt) => (
                  <li key={wt.id} className="flex-col items-start">
                    <div>
                      <strong>{wt.branch}</strong>
                      <div className="muted break-all">{wt.path}</div>
                      <div className="muted">
                        {wt.state === 'active' ? t('worktreeActive') : t('worktreeDiscarded')}
                        {wt.task_id ? ` · ${wt.task_id}` : ''}
                      </div>
                    </div>
                    {wt.state === 'active' && (
                      <div className="flex flex-wrap gap-2xs">
                        <Button variant="ghost" onClick={() => setSelectedWorktree(wt)}>
                          {t('editorFiles')}
                        </Button>
                        <Button
                          variant="ghost"
                          onClick={() =>
                            void run(async () => {
                              const data = await client.diffADEWorktree(wt.id);
                              setDiff({ worktree: wt, data });
                            })
                          }
                        >
                          {t('worktreeDiff')}
                        </Button>
                        <Button
                          variant="ghost"
                          onClick={() => void run(() => client.mergeADEWorktree(wt.id).then(() => undefined))}
                        >
                          {t('worktreeMerge')}
                        </Button>
                        <Button
                          variant="danger"
                          onClick={() => {
                            if (window.confirm(t('worktreeDiscardConfirm'))) {
                              void run(() => client.discardADEWorktree(wt.id, true));
                            }
                          }}
                        >
                          {t('worktreeDiscard')}
                        </Button>
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            )}
            {diff !== null && (
              <div className="mt-sm">
                <h3 className="m-0 font-display text-[15px] font-bold">
                  {t('worktreeDiff')}: {diff.worktree.branch}
                </h3>
                {diff.data.changes.length === 0 ? (
                  <p className="muted">{t('worktreeDiffEmpty')}</p>
                ) : (
                  <ul className="list">
                    {diff.data.changes.map((c) => (
                      <li key={`${c.path}-${c.index}-${c.worktree}`}>
                        <span className="font-mono text-[12px]">{c.path}</span>
                        <span className="muted">
                          {c.index || ' '}
                          {c.worktree || ' '}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            )}
          </div>
        </div>
      </Card>
      {selectedWorktree !== null && selectedWorktree.state === 'active' && (
        <Card title={`${t('editorFiles')}: ${selectedWorktree.branch}`}>
          <p className="muted">{t('editorHint')}</p>
          <WorktreePanel
            key={selectedWorktree.id}
            client={client}
            t={t}
            worktree={selectedWorktree}
            onChanged={refresh}
          />
        </Card>
      )}
    </section>
  );
}

function WorktreePanel({ client, t, worktree }: ScreenProps & { worktree: ADEWorktree; onChanged: () => void }) {
  const [entries, setEntries] = useState<ADETreeEntry[] | null>(null);
  const [panelError, setPanelError] = useState<string | null>(null);
  const [path, setPath] = useState<string | null>(null);
  const [loadRevision, setLoadRevision] = useState(0);
  const [loadedBase, setLoadedBase] = useState<string>('');
  const [text, setText] = useState<string>('');
  const [savedText, setSavedText] = useState<string>('');
  const [saving, setSaving] = useState(false);
  const [fileDiff, setFileDiff] = useState<string | null>(null);
  // Counts file selections: an answer for an earlier selection must not touch the open file.
  const selection = useRef(0);

  const describe = useCallback(
    (err: unknown) => {
      if (err instanceof Error && err.message.toLowerCase().includes('changed since')) {
        return t('editorReloadConflict');
      }
      return err instanceof Error ? err.message : String(err);
    },
    [t],
  );

  useEffect(() => {
    let active = true;
    client.listADEFiles(worktree.id).then(
      (list) => {
        if (active) setEntries(list.filter((entry) => !entry.dir));
      },
      (err: unknown) => {
        if (active) setPanelError(describe(err));
      },
    );
    return () => {
      active = false;
    };
  }, [client, worktree.id, describe]);

  async function openFile(nextPath: string) {
    if (path !== null && text !== savedText && !window.confirm(t('editorDiscardConfirm'))) return;
    selection.current += 1;
    const current = selection.current;
    setPanelError(null);
    setFileDiff(null);
    try {
      const file = await client.readADEFile(worktree.id, nextPath);
      if (selection.current !== current) return;
      const decoded = decodeEditableText(file.content);
      if (decoded === null) {
        setPath(null);
        setPanelError(`${nextPath}: ${t('editorNotText')}`);
        return;
      }
      setPath(nextPath);
      setLoadRevision(current);
      setLoadedBase(file.content);
      setText(decoded);
      setSavedText(decoded);
    } catch (err) {
      if (selection.current === current) setPanelError(describe(err));
    }
  }

  async function saveFile(snapshot: string) {
    if (path === null) return;
    const current = selection.current;
    const content = textToBase64(snapshot);
    setPanelError(null);
    setSaving(true);
    try {
      await client.writeADEFile(worktree.id, { path, expected: loadedBase, content });
      if (selection.current !== current) return;
      setLoadedBase(content);
      setSavedText(snapshot);
    } catch (err) {
      setPanelError(`${path}: ${describe(err)}`);
    } finally {
      setSaving(false);
    }
  }

  async function showDiff() {
    if (path === null) return;
    const current = selection.current;
    setPanelError(null);
    try {
      const result = await client.diffADEFile(worktree.id, path);
      if (selection.current === current) setFileDiff(result.diff || t('worktreeDiffEmpty'));
    } catch (err) {
      if (selection.current === current) setPanelError(describe(err));
    }
  }

  return (
    <div className="flex flex-col gap-sm">
      {panelError && (
        <p className="error" role="alert">
          {panelError}
        </p>
      )}
      {entries === null ? (
        <p className="muted">{t('commonLoading')}</p>
      ) : entries.length === 0 ? (
        <p className="muted">{t('worktreeDiffEmpty')}</p>
      ) : (
        <div className="grid grid-cols-[minmax(180px,240px)_minmax(0,1fr)] items-start gap-md">
          <ul className="list max-h-[460px] overflow-y-auto">
            {entries.map((entry) => (
              <li key={entry.path}>
                <button
                  type="button"
                  className={`cursor-pointer border-0 bg-transparent p-0 text-left font-mono text-[12px] ${
                    entry.path === path ? 'font-bold text-ink' : 'text-ink-soft'
                  }`}
                  onClick={() => void openFile(entry.path)}
                >
                  {entry.path}
                </button>
              </li>
            ))}
          </ul>
          <div className="min-w-0">
            {path === null ? (
              <p className="muted">{t('editorNoFile')}</p>
            ) : (
              <>
                <FileEditor
                  key={`${worktree.id}:${path}:${loadRevision}`}
                  path={path}
                  value={text}
                  t={t}
                  dirty={text !== savedText}
                  saving={saving}
                  onSave={(snapshot) => void saveFile(snapshot)}
                  onReload={() => void openFile(path)}
                  onChange={setText}
                />
                <div className="mt-2xs">
                  <Button variant="ghost" size="sm" onClick={() => void showDiff()} disabled={saving}>
                    {t('editorFileDiff')}
                  </Button>
                </div>
                {fileDiff !== null && (
                  <pre className="mt-2xs max-h-[240px] overflow-auto rounded-sm border border-line bg-paper p-xs font-mono text-[11.5px]">
                    {fileDiff}
                  </pre>
                )}
              </>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

function ProjectForm({ client, t, onCreated }: ScreenProps & { onCreated: () => void }) {
  const [name, setName] = useState('');
  const [repoPath, setRepoPath] = useState('');
  const [defaultBase, setDefaultBase] = useState('');
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFormError(null);
    setBusy(true);
    try {
      await client.createADEProject({ name, repo_path: repoPath, default_base: defaultBase || undefined });
      setName('');
      setRepoPath('');
      setDefaultBase('');
      onCreated();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="flex flex-col gap-sm" onSubmit={(event) => void submit(event)}>
      <Field label={t('projectName')}>
        <Input value={name} onChange={(event) => setName(event.target.value)} required maxLength={80} />
      </Field>
      <Field label={t('projectPath')} hint={t('projectPathHint')}>
        <Input value={repoPath} onChange={(event) => setRepoPath(event.target.value)} required />
      </Field>
      <Field label={t('projectBase')}>
        <Input value={defaultBase} onChange={(event) => setDefaultBase(event.target.value)} />
      </Field>
      {formError && (
        <p className="error" role="alert">
          {formError}
        </p>
      )}
      <div className="flex justify-end">
        <Button type="submit" disabled={busy}>
          {t('projectSubmit')}
        </Button>
      </div>
    </form>
  );
}

function WorktreeForm({
  client,
  t,
  projects,
  onCreated,
}: ScreenProps & { projects: ADEProject[]; onCreated: () => void }) {
  const [projectId, setProjectId] = useState('');
  const [taskId, setTaskId] = useState('');
  const [name, setName] = useState('');
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (projectId === '' && projects[0]) {
      setProjectId(projects[0].id);
    }
  }, [projectId, projects]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFormError(null);
    setBusy(true);
    try {
      await client.createADEWorktree({
        project_id: projectId,
        task_id: taskId || undefined,
        name,
      });
      setTaskId('');
      setName('');
      onCreated();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  if (projects.length === 0) {
    return <p className="muted">{t('projectEmpty')}</p>;
  }

  return (
    <form className="flex flex-col gap-sm" onSubmit={(event) => void submit(event)}>
      <Field label={t('worktreeProject')}>
        <Select value={projectId} onChange={(event) => setProjectId(event.target.value)} required>
          {projects.map((project) => (
            <option key={project.id} value={project.id}>
              {project.name}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t('worktreeName')}>
        <Input value={name} onChange={(event) => setName(event.target.value)} required maxLength={80} />
      </Field>
      <Field label={t('worktreeTask')}>
        <Input value={taskId} onChange={(event) => setTaskId(event.target.value)} />
      </Field>
      {formError && (
        <p className="error" role="alert">
          {formError}
        </p>
      )}
      <div className="flex justify-end">
        <Button type="submit" disabled={busy}>
          {t('worktreeSubmit')}
        </Button>
      </div>
    </form>
  );
}
