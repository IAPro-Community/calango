import { vi } from 'vitest';
import { loadSession } from '../api';
import { type FakeApi, sessionFixture } from './fakeApi';

/**
 * primeSession installs the fake fetch and opens a session, which is what the real app does
 * before a screen renders: the CSRF token only exists after the cookie exchange.
 */
export async function primeSession(api: FakeApi) {
  vi.stubGlobal('fetch', api.fetch);
  api.state.session ??= sessionFixture();
  const session = await loadSession();
  if (session === null) {
    throw new Error('fake daemon refused the session');
  }
  return session;
}
