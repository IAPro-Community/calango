import { useCallback, useRef, useState, type FormEvent } from 'react';
import type { Agent, Run, Task, TaskHistoryEntry } from '@calango/sdk-ts';
import { useOperationKey } from '../useOperationKey';
import { usePoll } from '../usePoll';
import type { MessageKey } from '../i18n';
import type { ScreenProps } from './props';
import { Button, Card, Field, Input, PageHeader, Select, Textarea } from '@';

// Tasks board (#207): owner-scoped tasks over the real /v1/tasks routes. Open
// work is shown on the board; done and cancelled tasks remain available below
// without collapsing the editorial state into run execution state.
export function TasksScreen({ client, t }: ScreenProps) {
  const load = useCallback(async () => {
    const [tasks, agents] = await Promise.all([client.listTasks(), client.listAgents()]);
    return { tasks, agents };
  }, [client]);
  const { data, error, refresh } = usePoll(load, 10_000);
  const [actionError, setActionError] = useState<string | null>(null);
  const [details, setDetails] = useState<Details | null>(null);
  // Each load of the details has a number: a late answer never fills another task.
  const generation = useRef(0);
  // The task on screen now, not the one of the render that started a request.
  const selected = useRef<string | null>(null);

  const tasks = data?.tasks ?? [];
  const agents = data?.agents ?? [];
  const open = tasks.filter((task) => task.state === 'open');
  const closed = tasks.filter((task) => task.state !== 'open');

  async function mutate(task: Task, action: () => Promise<Task | undefined>) {
    setActionError(null);
    try {
      const changed = await action();
      if (selected.current === task.id) {
        if (changed) void openDetails(changed);
        else closeDetails();
      }
    } catch (err) {
      setActionError(describeError(err, t));
    }
    refresh();
  }

  function closeDetails() {
    generation.current += 1;
    selected.current = null;
    setDetails(null);
  }

  async function openDetails(task: Task) {
    generation.current += 1;
    const current = generation.current;
    selected.current = task.id;
    setDetails({ task, runs: null, history: null, error: null });
    try {
      const [runs, history] = await Promise.all([client.listTaskRuns(task.id), client.getTaskHistory(task.id)]);
      if (generation.current === current) setDetails({ task, runs, history, error: null });
    } catch (err) {
      if (generation.current === current) {
        setDetails({ task, runs: null, history: null, error: describeError(err, t) });
      }
    }
  }

  return (
    <section className="flex flex-col gap-md" aria-busy={data === null && error === null}>
      <PageHeader title={t('navTasks')} />
      <p className="muted">{t('tasksIntro')}</p>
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
        <Card title={t('taskCreate')}>
          <TaskForm client={client} t={t} agents={agents} onCreated={refresh} />
        </Card>
        <div className="flex flex-col gap-md">
          <TaskColumn
            title={t('taskOpen')}
            tasks={open}
            agents={agents}
            client={client}
            t={t}
            onChanged={(task, action) => void mutate(task, action)}
            onSelect={(task) => void openDetails(task)}
          />
          <TaskColumn
            title={t('taskDone')}
            tasks={closed.filter((task) => task.state === 'done')}
            agents={agents}
            client={client}
            t={t}
            onChanged={(task, action) => void mutate(task, action)}
            onSelect={(task) => void openDetails(task)}
          />
          <TaskColumn
            title={t('taskCancelled')}
            tasks={closed.filter((task) => task.state === 'cancelled')}
            agents={agents}
            client={client}
            t={t}
            onChanged={(task, action) => void mutate(task, action)}
            onSelect={(task) => void openDetails(task)}
          />
        </div>
      </div>
      {details !== null && (
        <Card title={details.task.title}>
          <TaskDetails {...details} t={t} />
        </Card>
      )}
    </section>
  );
}

const RUN_STATUS_KEY: Record<NonNullable<Run['status']>, MessageKey> = {
  queued: 'runQueued',
  running: 'runRunning',
  waiting_approval: 'runWaitingApproval',
  done: 'runDone',
  failed: 'runFailed',
  stopped: 'runStopped',
};

interface Details {
  task: Task;
  runs: Run[] | null;
  history: TaskHistoryEntry[] | null;
  error: string | null;
}

function describeError(err: unknown, t: ScreenProps['t']): string {
  const message = err instanceof Error ? err.message : String(err);
  if (message.toLowerCase().includes('revision')) return t('taskRevisionConflict');
  return message;
}

function TaskForm({ client, t, agents, onCreated }: ScreenProps & { agents: Agent[]; onCreated: () => void }) {
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [agentId, setAgentId] = useState('');
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const operation = useOperationKey();

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFormError(null);
    setBusy(true);
    try {
      const input = { title, description: description || undefined, agent_id: agentId || undefined };
      await client.createTask(input, operation.keyFor(input));
      operation.finish();
      setTitle('');
      setDescription('');
      onCreated();
    } catch (err) {
      setFormError(describeError(err, t));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="flex flex-col gap-sm" onSubmit={(event) => void submit(event)}>
      <Field label={t('taskName')}>
        <Input value={title} onChange={(event) => setTitle(event.target.value)} required maxLength={200} />
      </Field>
      <Field label={t('taskDescription')}>
        <Textarea value={description} onChange={(event) => setDescription(event.target.value)} rows={3} />
      </Field>
      <Field label={t('taskAgent')}>
        <Select value={agentId} onChange={(event) => setAgentId(event.target.value)}>
          <option value="">{t('taskAgentUnassigned')}</option>
          {agents.map((agent) => (
            <option key={agent.id} value={agent.id}>
              {agent.name}
            </option>
          ))}
        </Select>
      </Field>
      {formError && (
        <p className="error" role="alert">
          {formError}
        </p>
      )}
      <div className="flex justify-end">
        <Button type="submit" disabled={busy}>
          {t('taskCreateSubmit')}
        </Button>
      </div>
    </form>
  );
}

function TaskColumn({
  title,
  tasks,
  agents,
  client,
  t,
  onChanged,
  onSelect,
}: ScreenProps & {
  title: string;
  tasks: Task[];
  agents: Agent[];
  onChanged: (task: Task, action: () => Promise<Task | undefined>) => void;
  onSelect: (task: Task) => void;
}) {
  return (
    <Card title={title}>
      {tasks.length === 0 ? (
        <p className="muted">{t('taskEmpty')}</p>
      ) : (
        <ul className="list">
          {tasks.map((task) => (
            <li key={task.id} className="flex-col items-start">
              <div>
                <button
                  type="button"
                  className="cursor-pointer border-0 bg-transparent p-0 text-left font-body text-[14px] font-semibold text-ink"
                  onClick={() => onSelect(task)}
                >
                  {task.title}
                </button>
                <div className="muted">
                  {task.origin === 'run_reference' ? t('taskOriginRunReference') : t('taskOriginManual')}
                  {task.agent_id ? ` · ${agents.find((a) => a.id === task.agent_id)?.name ?? task.agent_id}` : ''}
                  {task.latest_run_status ? ` · ${t(RUN_STATUS_KEY[task.latest_run_status])}` : ''}
                </div>
              </div>
              <div className="flex flex-wrap gap-2xs">
                {task.state === 'open' && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      onChanged(task, () =>
                        client.replaceTask(task.id, {
                          title: task.title,
                          description: task.description,
                          agent_id: task.agent_id,
                          state: 'done',
                          revision: task.revision,
                        }),
                      )
                    }
                  >
                    {t('taskFinish')}
                  </Button>
                )}
                {task.state !== 'cancelled' && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      onChanged(task, () =>
                        client.replaceTask(task.id, {
                          title: task.title,
                          description: task.description,
                          agent_id: task.agent_id,
                          state: 'cancelled',
                          revision: task.revision,
                        }),
                      )
                    }
                  >
                    {t('taskCancel')}
                  </Button>
                )}
                <Button
                  variant="danger"
                  size="sm"
                  onClick={() => {
                    if (window.confirm(t('taskDeleteConfirm'))) {
                      onChanged(task, async () => {
                        await client.deleteTask(task.id, task.revision);
                        return undefined;
                      });
                    }
                  }}
                >
                  {t('taskDelete')}
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

function TaskDetails({ task, runs, history, error, t }: Details & { t: ScreenProps['t'] }) {
  if (error !== null) {
    return (
      <p className="error" role="alert">
        {error}
      </p>
    );
  }
  return (
    <div className="flex flex-col gap-sm">
      {task.description && <p className="m-0 whitespace-pre-wrap">{task.description}</p>}
      <h3 className="m-0 font-display text-[14px] font-bold">{t('taskRuns')}</h3>
      {runs === null ? (
        <p className="muted">{t('commonLoading')}</p>
      ) : runs.length === 0 ? (
        <p className="muted">{t('taskRunsEmpty')}</p>
      ) : (
        <ul className="list">
          {runs.map((run) => (
            <li key={run.id}>
              <span className="font-mono text-[12px]">{run.id}</span>
              <span className="muted">{run.status ? t(RUN_STATUS_KEY[run.status]) : null}</span>
            </li>
          ))}
        </ul>
      )}
      <h3 className="m-0 font-display text-[14px] font-bold">{t('taskHistory')}</h3>
      {history === null ? (
        <p className="muted">{t('commonLoading')}</p>
      ) : history.length === 0 ? (
        <p className="muted">{t('taskHistoryEmpty')}</p>
      ) : (
        <ul className="list">
          {history.map((entry) => (
            <li key={entry.id}>
              <span className="font-mono text-[12px]">{entry.action}</span>
              <span className="muted">
                {entry.actor_kind}:{entry.actor_id}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
