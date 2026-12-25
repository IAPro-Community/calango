import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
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
    await user.click(within(row).getByRole('button', { name: t('taskFinish') }));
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
    expect(screen.getByText(t('runRunning'))).toBeInTheDocument();
    expect(screen.queryByText(/· running/)).not.toBeInTheDocument();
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
    await user.click(within(row).getByRole('button', { name: t('taskCancel') }));
    expect(await screen.findByText(t('taskRevisionConflict'))).toBeInTheDocument();
  });

  it('mantém a chave ao repetir a criação que falhou e usa outra na tarefa seguinte', async () => {
    const user = userEvent.setup();
    const keys: string[] = [];
    const client = fakeClient({
      listTasks: async () => [],
      listAgents: async () => [],
      createTask: async (_input, key) => {
        keys.push(key);
        if (keys.length === 1) throw new Error('fetch failed');
        return aTask() as never;
      },
    });
    render(<TasksScreen client={client} t={t} />);
    const submit = screen.getByRole('button', { name: t('taskCreateSubmit') });
    await user.type(screen.getByLabelText(t('taskName')), 'Compras');
    await user.click(submit);
    expect(await screen.findByText('fetch failed')).toBeInTheDocument();
    await user.click(submit);
    await waitFor(() => expect(screen.getByLabelText(t('taskName'))).toHaveValue(''));
    await user.type(screen.getByLabelText(t('taskName')), 'Compras');
    await user.click(submit);
    await waitFor(() => expect(keys).toHaveLength(3));
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[0]);
  });

  it('não mostra na tarefa aberta os detalhes atrasados de outra', async () => {
    const user = userEvent.setup();
    let release: (runs: unknown) => void = () => undefined;
    const late = new Promise((resolve) => {
      release = resolve;
    });
    const client = fakeClient({
      listTasks: async () => [aTask(), aTask({ id: 'task-2', title: 'Pagar conta' })] as never,
      listAgents: async () => [],
      listTaskRuns: async (id) => (id === 'task-1' ? late : [{ id: 'run-2', status: 'done' }]) as never,
      getTaskHistory: async () => [],
    });
    render(<TasksScreen client={client} t={t} />);
    await user.click(await screen.findByText('Revisar contrato'));
    await user.click(screen.getByText('Pagar conta'));
    expect(await screen.findByText('run-2')).toBeInTheDocument();
    release([{ id: 'run-1', status: 'done' }]);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.queryByText('run-1')).not.toBeInTheDocument();
    expect(screen.getByText('run-2')).toBeInTheDocument();
  });

  it('atualiza os detalhes após concluir e fecha após excluir', async () => {
    const user = userEvent.setup();
    let task: ReturnType<typeof aTask> | null = aTask();
    let actions = ['task.created'];
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    const client = fakeClient({
      listTasks: async () => (task === null ? [] : [task]) as never,
      listAgents: async () => [],
      listTaskRuns: async () => [],
      getTaskHistory: async () =>
        actions.map((action, id) => ({ id: `ev-${id}`, at, actor_kind: 'owner', actor_id: 'me', action })) as never,
      replaceTask: async () => {
        task = { ...aTask(), state: 'done' as never, revision: '2' };
        actions = [...actions, 'task.updated'];
        return task as never;
      },
      deleteTask: async () => {
        task = null;
      },
    });
    render(<TasksScreen client={client} t={t} />);
    await user.click(await screen.findByText('Revisar contrato'));
    await screen.findByText('task.created');
    await user.click(screen.getByRole('button', { name: t('taskFinish') }));
    expect(await screen.findByText('task.updated')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: t('taskDelete') }));
    await waitFor(() => expect(screen.queryByText('Revisar contrato')).not.toBeInTheDocument());
    expect(screen.queryByText('task.updated')).not.toBeInTheDocument();
  });

  // held devolve um cliente com duas tarefas em que concluir e excluir a primeira só
  // terminam quando o teste libera a resposta.
  function held() {
    let release = () => undefined as void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    let changed = false;
    const client = fakeClient({
      listTasks: async () => [aTask(), aTask({ id: 'task-2', title: 'Pagar conta' })] as never,
      listAgents: async () => [],
      listTaskRuns: async (id) =>
        [{ id: `${id}-${changed && id === 'task-1' ? 'depois' : 'antes'}`, status: 'done' }] as never,
      getTaskHistory: async () => [],
      replaceTask: async () => {
        await gate;
        changed = true;
        return aTask({ state: 'done', revision: '2' }) as never;
      },
      deleteTask: async () => gate,
    });
    return { client, release: () => release() };
  }

  it.each(['taskFinish', 'taskDelete'] as const)(
    'mantém aberta a tarefa escolhida enquanto outra mudança termina (%s)',
    async (action) => {
      const user = userEvent.setup();
      const { client, release } = held();
      render(<TasksScreen client={client} t={t} />);
      const row = (await screen.findByText('Revisar contrato')).closest('li') as HTMLElement;
      await user.click(screen.getByText('Revisar contrato'));
      await screen.findByText('task-1-antes');
      await user.click(within(row).getByRole('button', { name: t(action) }));
      await user.click(screen.getByText('Pagar conta'));
      await screen.findByText('task-2-antes');
      release();
      await waitFor(() => expect(client.listTasks).toHaveBeenCalledTimes(2));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(screen.getByText('task-2-antes')).toBeInTheDocument();
      expect(screen.queryByText(/^task-1-/)).not.toBeInTheDocument();
    },
  );

  it('recarrega a tarefa aberta durante a própria mudança', async () => {
    const user = userEvent.setup();
    const { client, release } = held();
    render(<TasksScreen client={client} t={t} />);
    const row = (await screen.findByText('Revisar contrato')).closest('li') as HTMLElement;
    await user.click(within(row).getByRole('button', { name: t('taskFinish') }));
    await user.click(screen.getByText('Revisar contrato'));
    await screen.findByText('task-1-antes');
    release();
    expect(await screen.findByText('task-1-depois')).toBeInTheDocument();
  });

  it('mostra o erro no lugar do carregamento quando os detalhes falham', async () => {
    const user = userEvent.setup();
    const client = fakeClient({
      listTasks: async () => [aTask()] as never,
      listAgents: async () => [],
      listTaskRuns: async () => {
        throw new Error('fetch failed');
      },
      getTaskHistory: async () => [],
    });
    render(<TasksScreen client={client} t={t} />);
    await user.click(await screen.findByText('Revisar contrato'));
    expect(await screen.findByText('fetch failed')).toBeInTheDocument();
    expect(screen.queryByText(t('commonLoading'))).not.toBeInTheDocument();
  });
});
