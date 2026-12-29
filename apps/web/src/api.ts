import { ownerPath, ownerResponse } from '../../shared/RemoteAccess';
import type { OwnerRequest } from '@iapro/sdk-react';
import { createClient, type Approval, type CalangoClient } from '@calango/sdk-ts';

/**
 * A sessão do Web (#204). O navegador guarda só o id opaco da sessão, num cookie HttpOnly
 * definido pelo daemon; o token do dispositivo nunca chega aqui. O CSRF vai em um header
 * em toda escrita, e o fetch usa "same-origin" para o cookie viajar.
 */
/**
 * ApprovalView is the approval as the product needs it. The daemon already answers with
 * seq, digest, decided_at and expires_at; the OpenAPI contract still describes only the
 * first fields, so the Web reads them through this view until the schema is updated.
 */
export interface ApprovalView extends Approval {
  seq?: number;
  digest?: string;
  decided_at?: string;
  expires_at?: string;
}

export interface WebSession {
  local_owner_available?: boolean;
  device_id: string;
  device_name: string;
  scope: string;
  csrf_token?: string;
  expires_at: string;
  timezone: string;
}

let csrfToken: string | null = null;
let unauthorizedHandler: (() => void) | null = null;
let client: CalangoClient | null = null;

/** setUnauthorizedHandler lets the shell drop to the login screen when a session dies. */
export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

function handleStatus(status: number): void {
  if (status === 401) {
    csrfToken = null;
    unauthorizedHandler?.();
  }
}

async function guardedFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const response = await fetch(input, init);
  handleStatus(response.status);
  return response;
}

/** approvalViews adapts the SDK list to the view with the receipt fields. */
export function approvalViews(list: Approval[]): ApprovalView[] {
  return list as ApprovalView[];
}

export function webClient(): CalangoClient {
  client ??= createClient({
    baseUrl: '',
    credentials: 'same-origin',
    headers: () => {
      const headers: Record<string, string> = {};
      if (csrfToken !== null) headers['X-CSRF-Token'] = csrfToken;
      return headers;
    },
    fetch: guardedFetch,
  });
  return client;
}

interface ErrorBody {
  error?: { code?: string; message?: string };
}

async function errorMessage(response: Response): Promise<{ code: string; message: string }> {
  try {
    const body = (await response.json()) as ErrorBody;
    return {
      code: body.error?.code ?? 'internal',
      message: body.error?.message ?? response.statusText,
    };
  } catch {
    return { code: 'internal', message: response.statusText || `HTTP ${response.status}` };
  }
}

export class LoginError extends Error {
  constructor(
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = 'LoginError';
  }
}

/** login exchanges a single-use pairing code for a session cookie. */
export async function login(pairingCode: string, deviceName: string): Promise<WebSession> {
  const response = await fetch('/v1/web/session', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ pairing_code: pairingCode, device_name: deviceName }),
  });
  if (!response.ok) {
    const { code, message } = await errorMessage(response);
    throw new LoginError(code, message);
  }
  const session = (await response.json()) as WebSession;
  csrfToken = session.csrf_token ?? null;
  return session;
}

/** loadSession returns the current session, or null when there is none. */
let bootPromise: Promise<WebSession | null> | undefined;

export const ownerRequest: OwnerRequest = async (path, init) => {
  if (!csrfToken) throw new Error('Session required');
  return ownerResponse(
    await fetch(ownerPath(path), {
      ...init,
      credentials: 'same-origin',
      redirect: 'error',
      cache: 'no-store',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken },
    }),
  );
};

export async function loadSession(): Promise<WebSession | null> {
  if (bootPromise) return bootPromise;
  if (location.hash.startsWith('#boot=')) {
    const boot = location.hash.slice(6);
    history.replaceState(null, '', location.pathname);
    if (!/^[A-Za-z0-9_-]{43}$/.test(boot)) throw new Error('Invalid entry');
    bootPromise = fetch('/v1/web/session', {
      method: 'POST',
      credentials: 'same-origin',
      redirect: 'error',
      cache: 'no-store',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ remote_boot: boot }),
    })
      .then(async (response) => {
        if (!response.ok) throw new Error('Session unavailable');
        const session = (await response.json()) as WebSession;
        csrfToken = session.csrf_token ?? null;
        return session;
      })
      .finally(() => {
        bootPromise = undefined;
      });
    return bootPromise;
  }
  const response = await fetch('/v1/web/session', { credentials: 'same-origin' });
  if (response.status === 401) {
    csrfToken = null;
    return null;
  }
  if (!response.ok) {
    throw new Error((await errorMessage(response)).message);
  }
  const session = (await response.json()) as WebSession;
  csrfToken = session.csrf_token ?? null;
  return session;
}

/** logout ends the session on the server and clears the cookie. */
export async function logout(): Promise<void> {
  try {
    const headers: Record<string, string> = {};
    if (csrfToken !== null) headers['X-CSRF-Token'] = csrfToken;
    await fetch('/v1/web/session', { method: 'DELETE', credentials: 'same-origin', headers });
  } finally {
    csrfToken = null;
  }
}
