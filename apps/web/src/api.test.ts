import { describe, expect, it, vi } from 'vitest';
import { login, LoginError, loadSession, logout } from './api';
import { createFakeApi, sessionFixture } from './test/fakeApi';

describe('sessão web', () => {
  it('não encontra sessão quando o daemon responde 401', async () => {
    const api = createFakeApi();
    vi.stubGlobal('fetch', api.fetch);
    await expect(loadSession()).resolves.toBeNull();
  });

  it('troca o código de emparelhamento por sessão e guarda o CSRF em memória', async () => {
    const api = createFakeApi();
    vi.stubGlobal('fetch', api.fetch);

    const session = await login('abcd2345', 'Navegador de teste');
    expect(session.device_name).toBe('Navegador de teste');
    expect(session.timezone).toBe('America/Sao_Paulo');
    const post = api.calls.find((call) => call.method === 'POST');
    expect(post?.path).toBe('/v1/web/session');

    await logout();
    const logoutCall = api.calls.find((call) => call.method === 'DELETE');
    expect(logoutCall).toBeDefined();
    // O logout com sessão válida é uma escrita: leva o CSRF como qualquer outra.
    expect(logoutCall?.csrf).toBe(sessionFixture().csrf_token);
    expect(api.state.session).toBeNull();
  });

  it('recusa código inválido sem criar sessão', async () => {
    const api = createFakeApi();
    vi.stubGlobal('fetch', api.fetch);

    await expect(login('ZZZZ9999', 'x')).rejects.toBeInstanceOf(LoginError);
    expect(api.state.session).toBeNull();
  });

  it('não grava nada em localStorage', async () => {
    const api = createFakeApi({ session: null });
    vi.stubGlobal('fetch', api.fetch);
    await login('ABCD2345', 'Navegador');
    expect(window.localStorage.getItem('calango.csrf')).toBeNull();
    expect(window.localStorage.getItem('calango.token')).toBeNull();
  });
});

it('apaga o fragmento antes da troca e evita duas trocas no StrictMode', async () => {
  const code = 'a'.repeat(43);
  history.replaceState(null, '', `/web/#boot=${code}`);
  const exchange = vi.fn(async (url: string, init?: RequestInit) => {
    expect(location.hash).toBe('');
    expect(url).toBe('/v1/web/session');
    expect(JSON.parse(String(init?.body))).toEqual({ remote_boot: code });
    expect(init?.redirect).toBe('error');
    return Response.json(sessionFixture());
  });
  vi.stubGlobal('fetch', exchange);
  const [a, b] = await Promise.all([loadSession(), loadSession()]);
  expect(a).toEqual(b);
  expect(exchange).toHaveBeenCalledTimes(1);
});
