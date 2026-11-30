import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { App } from './App';
import { createFakeApi, sessionFixture } from './test/fakeApi';
import { t } from './test/i18n';
import { renderWithProviders } from './test/render';

// O shell completo abre com uma sessão do daemon. A sessão vem do cookie: o teste injeta a
// resposta de GET /v1/web/session, sem token no browser.
describe('App', () => {
  it('monta sem provider externo (o entrypoint real não embrulha nada)', async () => {
    const api = createFakeApi({ session: null });
    vi.stubGlobal('fetch', api.fetch);
    // O main.tsx monta <App/> e nada mais: se o App não prover o contexto de idioma, a
    // tela quebra em branco no navegador (useI18n fora do LocaleProvider).
    render(<App />);
    expect(await screen.findByRole('heading', { name: t('webLoginHeading') })).toBeInTheDocument();
  });

  it('mostra o login quando não há sessão', async () => {
    const api = createFakeApi({ session: null });
    vi.stubGlobal('fetch', api.fetch);
    renderWithProviders(<App />);

    expect(await screen.findByRole('heading', { name: t('webLoginHeading') })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: t('webNavLabel') })).not.toBeInTheDocument();
  });

  it('abre o shell com a sessão existente e marca a seção atual', async () => {
    const api = createFakeApi({ session: sessionFixture() });
    vi.stubGlobal('fetch', api.fetch);
    renderWithProviders(<App />);

    expect(await screen.findByRole('heading', { name: t('webNavToday') })).toBeInTheDocument();
    expect(screen.getByText(`${t('webSignedInAs')} ${sessionFixture().device_name}`)).toBeInTheDocument();
    const today = screen.getByRole('button', { name: t('webNavToday') });
    expect(today).toHaveAttribute('aria-current', 'page');
    expect(screen.getByRole('button', { name: t('webLogout') })).toBeInTheDocument();
  });

  it('mostra decisões reais na Home e abre a revisão sem aprovar automaticamente', async () => {
    const api = createFakeApi({
      session: sessionFixture(),
      approvals: [
        {
          id: 'approval-attention',
          run_id: 'run-1',
          agent_id: 'agent-1',
          action: 'connector.write',
          target: 'repo:calango',
          args: {},
          status: 'pending',
        },
      ],
    });
    vi.stubGlobal('fetch', api.fetch);
    window.location.hash = '#/today';
    renderWithProviders(<App />);

    await screen.findByRole('heading', { name: t('webNavToday') });
    const main = screen.getByRole('main');
    expect(await within(main).findByText(`1 ${t('navPending')}`)).toBeInTheDocument();
    await userEvent.click(within(main).getByRole('button', { name: t('navApprovals') }));
    expect(await screen.findByText('connector.write')).toBeInTheDocument();
    expect(api.state.approvals[0].status).toBe('pending');
    window.history.replaceState(null, '', '#/today');
  });

  it('não apresenta falha ao consultar aprovações como ausência de pendências', async () => {
    const api = createFakeApi({
      session: sessionFixture(),
      failNext: { method: 'GET', path: '/v1/approvals', status: 503 },
    });
    vi.stubGlobal('fetch', api.fetch);
    window.location.hash = '#/today';
    renderWithProviders(<App />);

    await screen.findByRole('heading', { name: t('webNavToday') });
    const main = screen.getByRole('main');
    expect(await within(main).findByText(t('webErrorServer'))).toBeInTheDocument();
    expect(within(main).queryByText(t('approvalEmpty'))).not.toBeInTheDocument();
    // A falha injetada no fake continua valendo até o teste limpá-la: repetir a consulta
    // não pode transformar a indisponibilidade em "não há pendências".
    await userEvent.click(within(main).getByRole('button', { name: t('commonRetry') }));
    expect(await within(main).findByText(t('webErrorServer'))).toBeInTheDocument();
    expect(within(main).queryByText(t('approvalEmpty'))).not.toBeInTheDocument();
    // Com o nó respondendo de novo, a recuperação mostra o estado vazio verdadeiro.
    api.state.failNext = null;
    await userEvent.click(within(main).getByRole('button', { name: t('commonRetry') }));
    expect(await within(main).findByText(t('approvalEmpty'))).toBeInTheDocument();
  });

  it('explica o erro de boot e oferece tentar de novo', async () => {
    const api = createFakeApi({ failNext: { method: 'GET', path: '/v1/web/session', status: 500 } });
    vi.stubGlobal('fetch', api.fetch);
    renderWithProviders(<App />);

    expect(await screen.findByRole('alert')).toHaveTextContent(t('webBootError'));
    expect(screen.getByRole('button', { name: t('commonRetry') })).toBeInTheDocument();
  });
});
