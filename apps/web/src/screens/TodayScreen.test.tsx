import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { TodayScreen } from './TodayScreen';
import { agentFixture, createFakeApi, occurrenceFixture, routineFixture, sessionFixture } from '../test/fakeApi';
import { t } from '../test/i18n';
import { renderWithProviders } from '../test/render';
import { primeSession } from '../test/session';

const session = sessionFixture();

describe('TodayScreen', () => {
  it('cria a rotina diária no fuso do nó e mostra o horário', async () => {
    const api = createFakeApi({ routines: [] });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    expect(await screen.findByText(t('webPlanCreateDescription'))).toBeInTheDocument();
    expect(screen.getByText(`${t('webPlanTimezone')}: America/Sao_Paulo`)).toBeInTheDocument();

    const user = userEvent.setup();
    const time = screen.getByLabelText(new RegExp(t('webPlanTimeLabel')));
    fireEvent.change(time, { target: { value: '07:30' } });
    await user.click(screen.getByRole('button', { name: t('webPlanCreate') }));

    await waitFor(() => expect(api.state.routines).toHaveLength(1));
    expect(api.state.routines[0].schedule).toBe('30 7 * * *');
    expect(api.state.routines[0].name).toBe(t('webPlanRoutineName'));
    expect(api.state.routines[0].trigger_kind).toBe('cron');
    expect(await screen.findByRole('button', { name: t('webPlanRunNow') })).toBeInTheDocument();
  });

  it('mostra próxima execução e histórico no fuso do nó, não no do navegador', async () => {
    const instant = '2026-12-06T11:00:00Z';
    const api = createFakeApi({
      routines: [routineFixture({ id: 'routine-1', next_run_at: instant })],
      occurrences: { 'routine-1': [occurrenceFixture({ scheduled_for: instant, status: 'done' })] },
    });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);
    const localDate = new Intl.DateTimeFormat('pt-BR', {
      dateStyle: 'short',
      timeStyle: 'short',
      timeZone: 'America/Sao_Paulo',
    }).format(new Date(instant));

    await waitFor(() => expect(screen.getAllByText(localDate, { exact: true })).toHaveLength(2));
  });

  it('preserva o offset explícito quando o nó não informa um fuso reconhecido', async () => {
    const instant = '2026-12-06T08:00:00-03:00';
    const api = createFakeApi({ routines: [routineFixture({ next_run_at: instant })] });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={sessionFixture({ timezone: 'Local' })} />);

    expect(await screen.findByText(instant, { exact: true })).toBeInTheDocument();
  });

  it('explica o estado vazio quando não há agente', async () => {
    const api = createFakeApi({ agents: [] });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    expect(await screen.findByText(t('webPlanNoAgentTitle'))).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: t('webPlanCreate') })).not.toBeInTheDocument();
  });

  it('executa agora, pausa e mostra o histórico com recibo de estado', async () => {
    const api = createFakeApi({
      agents: [agentFixture()],
      routines: [routineFixture({ id: 'routine-1', conversation_id: undefined })],
      occurrences: { 'routine-1': [occurrenceFixture({ id: 'occ-1', status: 'done' })] },
      usage: [
        {
          key: 'agent-1',
          tokens_in: 100,
          tokens_out: 50,
          cost_micros: 900,
          cost_known_micros: 600,
          cost_estimated_micros: 300,
          cost_unknown_rows: 2,
        },
      ],
    });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    expect(await screen.findByRole('button', { name: t('webPlanRunNow') })).toBeInTheDocument();
    expect(await screen.findByText(t('webPlanStateDone'))).toBeInTheDocument();
    expect(screen.getByText('08:00')).toBeInTheDocument();
    expect(screen.getAllByText(t('usageCostUnknown')).length).toBeGreaterThan(0);
    expect(screen.getByText(/0[.,]0006/)).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: t('webPlanRunNow') }));
    expect(await screen.findByText(t('webPlanQueued'))).toBeInTheDocument();
    expect(api.calls.some((call) => call.path === '/v1/routines/routine-1/run')).toBe(true);

    await user.click(screen.getByRole('button', { name: t('routinePause') }));
    await waitFor(() => expect(api.state.routines[0].paused).toBe(true));
  });

  it.each([
    { status: 'done', label: 'webPlanStateDone' },
    { status: 'failed', label: 'webPlanStateFailed' },
  ] as const)('acompanha a execução manual até $status sem confundir recibos antigos', async ({ status, label }) => {
    const previous = occurrenceFixture({ id: 'anterior', status: 'done' });
    const api = createFakeApi({
      routines: [routineFixture({ id: 'routine-1' })],
      occurrences: { 'routine-1': [previous] },
    });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: t('webPlanRunNow') }));
    expect(await screen.findByText(t('webPlanQueued'))).toBeInTheDocument();
    const [manualRun] = api.state.occurrences['routine-1'];
    expect(manualRun.id).not.toBe(previous.id);
    expect(await screen.findByText(t('webPlanStatePending'))).toBeInTheDocument();

    api.state.occurrences['routine-1'] = [{ ...manualRun, status: 'running' }, previous];
    await user.click(screen.getByRole('button', { name: t('commonRefresh') }));
    expect(await screen.findByText(t('webPlanRunning'))).toBeInTheDocument();
    expect(screen.queryByText(t('webPlanQueued'))).not.toBeInTheDocument();

    api.state.occurrences['routine-1'] = [{ ...manualRun, status }, previous];
    await user.click(screen.getByRole('button', { name: t('commonRefresh') }));
    await waitFor(() => expect(screen.queryByText(t('webPlanRunning'))).not.toBeInTheDocument());
    expect(screen.queryByText(t('webPlanQueued'))).not.toBeInTheDocument();
    expect(screen.getAllByText(t(label))).toHaveLength(status === 'done' ? 2 : 1);
  });

  it('encerra o aviso quando a execução termina antes da primeira atualização do histórico', async () => {
    const api = createFakeApi({ routines: [routineFixture({ id: 'routine-1' })] });
    const fetch = api.fetch;
    api.fetch = async (input, init) => {
      const response = await fetch(input, init);
      if (init?.method === 'POST' && String(input).endsWith('/v1/routines/routine-1/run')) {
        const [manualRun] = api.state.occurrences['routine-1'];
        api.state.occurrences['routine-1'] = [{ ...manualRun, status: 'done' }];
      }
      return response;
    };
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: t('webPlanRunNow') }));
    expect(await screen.findByText(t('webPlanStateDone'))).toBeInTheDocument();
    expect(screen.queryByText(t('webPlanQueued'))).not.toBeInTheDocument();
  });

  it('não oferece execução manual enquanto o plano está pausado e reabilita ao retomar', async () => {
    const api = createFakeApi({ routines: [routineFixture({ id: 'routine-1', paused: true })] });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    const user = userEvent.setup();
    const runNow = await screen.findByRole('button', { name: t('webPlanRunNow') });
    expect(runNow).toBeDisabled();
    await user.click(runNow);
    expect(api.calls.some((call) => call.method === 'POST' && call.path === '/v1/routines/routine-1/run')).toBe(false);

    await user.click(screen.getByRole('button', { name: t('routineResume') }));
    await waitFor(() => expect(runNow).toBeEnabled());
    await user.click(runNow);
    expect(await screen.findByText(t('webPlanQueued'))).toBeInTheDocument();
  });

  it('preserva o histórico do plano encerrado e só cria outro mediante ação explícita', async () => {
    const oldPlan = routineFixture({ id: 'routine-1', ended_at: '2026-12-06T14:00:00Z' });
    const api = createFakeApi({
      routines: [oldPlan],
      occurrences: { 'routine-1': [occurrenceFixture({ status: 'done' })] },
    });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    expect(await screen.findByText(t('routineEnded'))).toBeInTheDocument();
    expect(await screen.findByText(t('webPlanStateDone'))).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: t('webPlanRunNow') })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: t('webPlanEdit') })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: t('routinePause') })).not.toBeInTheDocument();
    expect(api.state.routines).toEqual([oldPlan]);

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: t('webPlanCreate') }));
    expect(await screen.findByRole('button', { name: t('webPlanRunNow') })).toBeEnabled();
    expect(api.state.routines).toHaveLength(2);
    expect(api.state.routines[0]).toEqual(oldPlan);
    expect(api.state.occurrences['routine-1']).toHaveLength(1);
    expect(screen.queryByText(t('webPlanStateDone'))).not.toBeInTheDocument();
  });

  it('prefere o plano ativo se o navegador ainda lembra um plano encerrado', async () => {
    const oldPlan = routineFixture({ id: 'routine-1', ended_at: '2026-12-06T14:00:00Z' });
    const api = createFakeApi({ routines: [oldPlan, routineFixture({ id: 'routine-2', ended_at: null })] });
    await primeSession(api);
    window.localStorage.setItem('calango.planRoutine', oldPlan.id);
    renderWithProviders(<TodayScreen session={session} />);

    expect(await screen.findByRole('button', { name: t('webPlanRunNow') })).toBeEnabled();
    expect(screen.queryByText(t('routineEnded'))).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: t('webPlanCreate') })).not.toBeInTheDocument();
  });

  it('edita o horário e o prompt da rotina existente', async () => {
    const api = createFakeApi({
      agents: [agentFixture()],
      routines: [routineFixture({ id: 'routine-1' })],
    });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    expect(await screen.findByRole('button', { name: t('webPlanEdit') })).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: t('webPlanEdit') }));

    expect(await screen.findByRole('button', { name: t('webPlanSaveChanges') })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: t('webPlanCancelEdit') })).toBeInTheDocument();

    const time = screen.getByLabelText(new RegExp(t('webPlanTimeLabel')));
    fireEvent.change(time, { target: { value: '09:15' } });

    await user.click(screen.getByRole('button', { name: t('webPlanSaveChanges') }));

    await waitFor(() => expect(api.state.routines[0].schedule).toBe('15 9 * * *'));
    expect(await screen.findByRole('button', { name: t('webPlanRunNow') })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: t('webPlanSaveChanges') })).not.toBeInTheDocument();
  });

  it('cancela a edição sem alterar a rotina', async () => {
    const api = createFakeApi({
      agents: [agentFixture()],
      routines: [routineFixture({ id: 'routine-1' })],
    });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: t('webPlanEdit') }));

    expect(await screen.findByRole('button', { name: t('webPlanCancelEdit') })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: t('webPlanCancelEdit') }));

    expect(await screen.findByRole('button', { name: t('webPlanEdit') })).toBeInTheDocument();
    expect(api.state.routines[0].schedule).toBe('0 8 * * *');
  });

  it('mostra erro e permite tentar de novo quando a rotina não carrega', async () => {
    const api = createFakeApi({ failRoutes: [{ method: 'GET', path: '/v1/routines', status: 503 }] });
    await primeSession(api);
    renderWithProviders(<TodayScreen session={session} />);

    expect(await screen.findByRole('alert')).toHaveTextContent(t('webErrorServer'));
    expect(screen.queryByText(t('usageTokensTotal'))).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: t('commonRetry') })).toBeInTheDocument();
  });
});
