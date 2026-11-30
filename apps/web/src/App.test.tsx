import { render, screen } from '@testing-library/react';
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

  it('explica o erro de boot e oferece tentar de novo', async () => {
    const api = createFakeApi({ failNext: { method: 'GET', path: '/v1/web/session', status: 500 } });
    vi.stubGlobal('fetch', api.fetch);
    renderWithProviders(<App />);

    expect(await screen.findByRole('alert')).toHaveTextContent(t('webBootError'));
    expect(screen.getByRole('button', { name: t('commonRetry') })).toBeInTheDocument();
  });
});
