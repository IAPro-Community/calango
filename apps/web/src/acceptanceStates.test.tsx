import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { App } from './App';
import { TodayScreen } from './screens/TodayScreen';
import { createFakeApi, sessionFixture } from './test/fakeApi';
import { t } from './test/i18n';
import { renderWithProviders } from './test/render';
import { primeSession } from './test/session';

describe('estados de aceitação do Web (#188)', () => {
  it('anuncia carregamento enquanto a sessão inicial ainda está pendente', async () => {
    const api = createFakeApi({ session: sessionFixture() });
    let finishSessionLoad: ((response: Response) => void) | undefined;
    vi.stubGlobal(
      'fetch',
      vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
        const url = new URL(
          typeof input === 'string' ? input : input instanceof URL ? input.href : input.url,
          window.location.origin,
        );
        if (url.pathname === '/v1/web/session' && (init?.method ?? 'GET') === 'GET') {
          return new Promise<Response>((resolve) => {
            finishSessionLoad = resolve;
          });
        }
        return api.fetch(input, init);
      }),
    );

    render(<App />);

    expect(await screen.findByText(t('commonLoading'))).toBeInTheDocument();
    await waitFor(() => expect(finishSessionLoad).toBeTypeOf('function'));
    finishSessionLoad?.(
      new Response(JSON.stringify(sessionFixture()), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    expect(await screen.findByRole('heading', { name: t('webNavToday') })).toBeInTheDocument();
  });

  it('mostra o estado sem conexão quando uma consulta falha por rede', async () => {
    const api = createFakeApi();
    await primeSession(api);
    vi.stubGlobal(
      'fetch',
      vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
        const url = new URL(
          typeof input === 'string' ? input : input instanceof URL ? input.href : input.url,
          window.location.origin,
        );
        if (url.pathname === '/v1/routines') return Promise.reject(new TypeError('Failed to fetch'));
        return api.fetch(input, init);
      }),
    );

    renderWithProviders(<TodayScreen session={sessionFixture()} />);

    expect(await screen.findByRole('alert')).toHaveTextContent(t('webErrorOffline'));
    expect(screen.getByRole('button', { name: t('commonRetry') })).toBeInTheDocument();
  });

  it('leva o foco ao link de salto e mantém o controle focado identificável por teclado', async () => {
    const api = createFakeApi({ session: sessionFixture() });
    vi.stubGlobal('fetch', api.fetch);
    const user = userEvent.setup();
    render(<App />);

    const skipLink = await screen.findByRole('link', { name: t('webSkipToContent') });
    await user.tab();
    expect(skipLink).toHaveFocus();
    expect(skipLink.className).toContain('focus:not-sr-only');

    await user.tab();
    expect(document.activeElement).not.toBe(document.body);
    expect(document.activeElement).not.toBe(skipLink);
    expect(document.activeElement).toHaveClass(/focus-visible:outline-2/);
  });
});
