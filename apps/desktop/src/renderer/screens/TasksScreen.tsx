import { useCallback, useState, type FormEvent } from 'react';
import type { Agent, Run, Task, TaskHistoryEntry } from '@calango/sdk-ts';
import { usePoll } from '../usePoll';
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
  const [selected, setSelected] = useState<Task | null>(null);
  const [runs, setRuns] = useState<Run[] | null>(null);
  const [history, setHistory] = useState<TaskHistoryEntry[] | null>(null);

  const tasks = data?.tasks ?? [];
  const agents = data?.agents ?? [];
  const open = tasks.filter((task) => task.state === 'open');
  const closed = tasks.filter((task) => task.state !== 'open');

  async function mutate(action: () => Promise<unknown>) {
    setActionError(null);
    try {
      await action();
    } catch (err) {
      setActionError(describeError(err, t));
    }
    refresh();
  }

  async function openDetails(task: Task) {
    setActionError(null);
    setSelected(task);
    setRuns(null);
    setHistory(null);
    try {
      const [taskRuns, taskHistory] = await Promise.all([client.listTaskRuns(task.id), client.getTaskHistory(task.id)]);
      setRuns(taskRuns);
      setHistory(taskHistory);
    } catch (err) {
      setActionError(describeError(err, t));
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
            onChanged={(action) => void mutate(action)}
            onSelect={(task) => void openDetails(task)}
          />
          <TaskColumn
            title={t('taskDone')}
            tasks={closed.filter((task) => task.state === 'done')}
            agents={agents}
            client={client}
            t={t}
            onChanged={(action) => void mutate(action)}
            onSelect={(task) => void openDetails(task)}
          />
          <TaskColumn
            title={t('taskCancelled')}
            tasks={closed.filter((task) => task.state === 'cancelled')}
            agents={agents}
            client={client}
            t={t}
            onChanged={(action) => void mutate(action)}
            onSelect={(task) => void openDetails(task)}
          />
        </div>
      </div>
      {selected !== null && (
        <Card title={selected.title}>
          <TaskDetails task={selected} runs={runs} history={history} t={t} />
        </Card>
      )}
    </section>
  );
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
  const idempotencyKey = `${Date.now()}-${Math.random().toString(36).slice(2)}`;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFormError(null);
    setBusy(true);
    try {
      await client.createTask(
        { title, description: description || undefined, agent_id: agentId || undefined },
        idempotencyKey,
      );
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
  onChanged: (action: () => Promise<unknown>) => void;
  onSelect: (task: Task) => void;
}) {
  const mutate = onChanged;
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
                  {task.latest_run_status ? ` · ${task.latest_run_status}` : ''}
                </div>
              </div>
              <div className="flex flex-wrap gap-2xs">
                {task.state === 'open' && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      void mutate(() =>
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
                    {t('taskDone')}
                  </Button>
                )}
                {task.state !== 'cancelled' && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      void mutate(() =>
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
                    {t('taskCancelled')}
                  </Button>
                )}
                <Button
                  variant="danger"
                  size="sm"
                  onClick={() => {
                    if (window.confirm(t('taskDeleteConfirm'))) {
                      void mutate(() => client.deleteTask(task.id, task.revision));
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

function TaskDetails({
  task,
  runs,
  history,
  t,
}: {
  task: Task;
  runs: Run[] | null;
  history: TaskHistoryEntry[] | null;
  t: ScreenProps['t'];
}) {
  return (
    <div className="flex flex-col gap-sm">
      {task.description && <p className="m0 whitespace-pre-wrap">{task.description}</p>}
      <h3 className="m-0 font-display text-[14px] font-bold">{t('taskRuns')}</h3>
      {runs === null ? (
        <p className="muted">{t('commonLoading')}</p>
      ) : runs.length === 0 ? (
        <p className="muted">{t('taskEmpty')}</p>
      ) : (
        <ul className="list">
          {runs.map((run) => (
            <li key={run.id}>
              <span className="font-mono text-[12px]">{run.id}</span>
              <span className="muted">{run.status}</span>
            </li>
          ))}
        </ul>
      )}
      <h3 className="m-0 font-display text-[14px] font-bold">{t('taskHistory')}</h3>
      {history === null ? (
        <p className="muted">{t('commonLoading')}</p>
      ) : history.length === 0 ? (
        <p className="muted">{t('taskEmpty')}</p>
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
