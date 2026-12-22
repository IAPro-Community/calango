import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { fakeClient, tr } from '../test/fakes';
import { TasksScreen } from './TasksScreen';

const t = tr('en');
const at = '2026-12-22T12:00:00Z';

function aTask(patch: Record<string, unknown> = {}) {
  return {
    id: 'task-1',
    title: 'Revisar contrato',
    description: 'Descrição',
    origin: 'manual',
    state: 'open' as const,
    revision: '1',
    created_at: at,
    updated_at: at,
    ...patch,
  };
}

describe('TasksScreen', () => {
  it('lista vazio e cria uma tarefa com idempotência', async () => {
    const user = userEvent.setup();
    let tasks = [] as ReturnType<typeof aTask>[];
    const client = fakeClient({
      listTasks: async () => tasks as never,
      listAgents: async () => [],
      createTask: async (input) => {
        tasks = [aTask({ title: input.title, description: input.description ?? '' })];
        return tasks[0] as never;
      },
    });
    render(<TasksScreen client={client} t={t} />);
    expect((await screen.findAllByText(t('taskEmpty'))).length).toBeGreaterThan(0);
    await user.type(screen.getByLabelText(t('taskName')), 'Revisar contrato');
    await user.type(screen.getByLabelText(t('taskDescription')), 'Descrição');
    await user.click(screen.getByRole('button', { name: t('taskCreateSubmit') }));
    expect(client.createTask).toHaveBeenCalledWith(
      { title: 'Revisar contrato', description: 'Descrição', agent_id: undefined },
      expect.any(String),
    );
    expect(await screen.findByText('Revisar contrato')).toBeInTheDocument();
  });

  it('conclui uma tarefa aberta com a revisão atual', async () => {
    const user = userEvent.setup();
    const task = aTask();
    const client = fakeClient({
      listTasks: async () => [task] as never,
      listAgents: async () => [],
      replaceTask: async (_id, input) => aTask({ ...task, state: input.state, revision: '2' }) as never,
    });
    render(<TasksScreen client={client} t={t} />);
    const row = (await screen.findByText('Revisar contrato')).closest('li') as HTMLElement;
    await user.click(within(row).getByRole('button', { name: t('taskDone') }));
    expect(client.replaceTask).toHaveBeenCalledWith('task-1', {
      title: 'Revisar contrato',
      description: 'Descrição',
      agent_id: undefined,
      state: 'done',
      revision: '1',
    });
  });

  it('mostra runs e histórico reais ao abrir a tarefa', async () => {
    const user = userEvent.setup();
    const task = aTask({ latest_run_status: 'running' });
    const client = fakeClient({
      listTasks: async () => [task] as never,
      listAgents: async () => [],
      listTaskRuns: async () => [{ id: 'run-1', status: 'running' }] as never,
      getTaskHistory: async () =>
        [{ id: 'ev-1', at, actor_kind: 'owner', actor_id: 'me', action: 'task.created', facts: {} }] as never,
    });
    render(<TasksScreen client={client} t={t} />);
    await user.click(await screen.findByText('Revisar contrato'));
    expect(await screen.findByText('run-1')).toBeInTheDocument();
    expect(await screen.findByText('task.created')).toBeInTheDocument();
    expect(screen.getAllByText(/running/).length).toBeGreaterThan(0);
  });

  it('traduz conflito de revisão e não mascara o erro do daemon', async () => {
    const user = userEvent.setup();
    const task = aTask();
    const client = fakeClient({
      listTasks: async () => [task] as never,
      listAgents: async () => [],
      replaceTask: async () => {
        throw new Error('conflict: task revision changed');
      },
    });
    render(<TasksScreen client={client} t={t} />);
    const row = (await screen.findByText('Revisar contrato')).closest('li') as HTMLElement;
    await user.click(within(row).getByRole('button', { name: t('taskCancelled') }));
    expect(await screen.findByText(t('taskRevisionConflict'))).toBeInTheDocument();
  });
});
