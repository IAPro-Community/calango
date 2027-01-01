import type {
  Agent,
  Approval,
  Conversation,
  Message,
  Routine,
  RoutineOccurrence,
  RunDetail,
  UsageRow,
} from '@calango/sdk-ts';

/**
 * fakeApi is an in-memory daemon for the web tests: it answers the routes the client calls,
 * records every request, and lets a test inject a failure or a stream event. No network, no
 * provider and no token: the session is a fixed JSON body, as the cookie exchange returns.
 */
export interface FakeSession {
  device_id: string;
  device_name: string;
  scope: string;
  csrf_token: string;
  expires_at: string;
  timezone: string;
}

export interface FakeState {
  session: FakeSession | null;
  pairingCode: string;
  agents: Agent[];
  conversations: Conversation[];
  messages: Record<string, Message[]>;
  runs: Record<string, RunDetail>;
  approvals: Approval[];
  routines: Routine[];
  occurrences: Record<string, RoutineOccurrence[]>;
  usage: UsageRow[];
  /** Shape of the run created when a message is sent (status, error code). */
  sendRun: Partial<RunDetail>;
  /** The next request with this method and path prefix fails once. */
  failNext: { method: string; path: string; status: number; code?: string } | null;
  /**
   * Routes that keep failing until the test clears them, like a node that is down. A
   * screen that retries on its own must still show the error in this scenario.
   */
  failRoutes: { method: string; path: string; status: number; code?: string }[];
}

export interface RecordedCall {
  method: string;
  path: string;
  csrf: string | null;
  body: unknown;
}

export interface FakeApi {
  state: FakeState;
  calls: RecordedCall[];
  fetch: typeof fetch;
}

export function sessionFixture(overrides: Partial<FakeSession> = {}): FakeSession {
  return {
    device_id: 'dev-web-1',
    device_name: 'Navegador de teste',
    scope: 'full',
    csrf_token: 'csrf-token-1',
    expires_at: '2026-11-30T09:00:00Z',
    timezone: 'America/Sao_Paulo',
    ...overrides,
  };
}

export function agentFixture(overrides: Partial<Agent> = {}): Agent {
  return {
    id: 'agent-1',
    name: 'Assistente',
    role: '',
    instructions: '',
    providers: [],
    paused: false,
    ...overrides,
  } as Agent;
}

export function conversationFixture(overrides: Partial<Conversation> = {}): Conversation {
  return {
    id: 'conv-1',
    kind: 'dm',
    title: 'Conversa',
    created_at: '2026-11-29T09:00:00Z',
    ...overrides,
  } as Conversation;
}

export function messageFixture(overrides: Partial<Message> = {}): Message {
  return {
    id: 'msg-1',
    conversation_id: 'conv-1',
    author_kind: 'person',
    author_id: 'owner-1',
    body: 'Olá',
    created_at: '2026-11-29T09:00:00Z',
    ...overrides,
  } as Message;
}

export function routineFixture(overrides: Partial<Routine> = {}): Routine {
  return {
    id: 'routine-1',
    agent_id: 'agent-1',
    name: 'Planejar meu dia',
    prompt: 'Revise minhas pendências.',
    trigger_kind: 'cron',
    schedule: '0 8 * * *',
    run_on: 'pc',
    notify_on: 'news',
    paused: false,
    next_run_at: '2026-11-30T11:00:00Z',
    created_at: '2026-11-29T09:00:00Z',
    updated_at: '2026-11-29T09:00:00Z',
    ...overrides,
  } as Routine;
}

export function occurrenceFixture(overrides: Partial<RoutineOccurrence> = {}): RoutineOccurrence {
  return {
    id: 'occ-1',
    occurrence_id: 'occ-1',
    scheduled_for: '2026-11-29T11:00:00Z',
    status: 'done',
    attempt: 0,
    next_attempt_at: '2026-11-29T11:00:00Z',
    created_at: '2026-11-29T09:00:00Z',
    updated_at: '2026-11-29T09:00:00Z',
    ...overrides,
  } as RoutineOccurrence;
}

export function runFixture(overrides: Partial<RunDetail> = {}): RunDetail {
  return {
    id: 'run-1',
    agent_id: 'agent-1',
    conversation_id: 'conv-1',
    source_message_id: 'msg-1',
    trigger: 'message',
    status: 'running',
    tokens_in: 10,
    tokens_out: 0,
    steps: [],
    ...overrides,
  } as RunDetail;
}

export function createFakeApi(overrides: Partial<FakeState> = {}): FakeApi {
  const state: FakeState = {
    session: null,
    pairingCode: 'ABCD2345',
    agents: [agentFixture()],
    conversations: [conversationFixture()],
    messages: { 'conv-1': [messageFixture()] },
    runs: {},
    approvals: [],
    routines: [],
    occurrences: {},
    usage: [],
    sendRun: {},
    failNext: null,
    failRoutes: [],
    ...overrides,
  };
  const calls: RecordedCall[] = [];

  const json = (status: number, body: unknown) =>
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

  const handler = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const url = new URL(
      typeof input === 'string' ? input : input instanceof URL ? input.href : input.url,
      'http://localhost',
    );
    const method = (init?.method ?? 'GET').toUpperCase();
    const path = url.pathname;
    const headers = new Headers(init?.headers);
    const body = typeof init?.body === 'string' ? (JSON.parse(init.body) as unknown) : undefined;
    calls.push({ method, path: `${path}${url.search}`, csrf: headers.get('X-CSRF-Token'), body });

    // Uma rota em failRoutes está fora do ar: toda requisição correspondente falha até o
    // teste limpar a lista, então uma retentativa automática da tela não esconde o erro.
    const down = state.failRoutes.find((rule) => method === rule.method && path.startsWith(rule.path));
    if (down !== undefined) {
      return json(down.status, {
        error: { code: down.code ?? 'internal', message: 'falha simulada' },
      });
    }

    // Uma falha injetada em failNext vale para a próxima requisição correspondente: depois ela
    // é limpa, para que o teste prove a recuperação depois de tentar de novo.
    if (state.failNext !== null && method === state.failNext.method && path.startsWith(state.failNext.path)) {
      const failure = state.failNext;
      state.failNext = null;
      return json(failure.status, {
        error: { code: failure.code ?? 'internal', message: 'falha simulada' },
      });
    }

    if (path === '/v1/web/session') {
      if (method === 'POST') {
        const code = (body as { pairing_code?: string } | undefined)?.pairing_code ?? '';
        if (state.pairingCode === '' || code.toUpperCase() !== state.pairingCode.toUpperCase()) {
          return json(401, { error: { code: 'unauthorized', message: 'pairing code is invalid, used or expired' } });
        }
        state.pairingCode = '';
        state.session = sessionFixture();
        return json(201, state.session);
      }
      if (method === 'DELETE') {
        state.session = null;
        return new Response(null, { status: 204 });
      }
      if (state.session === null) {
        return json(401, { error: { code: 'unauthorized', message: 'no session' } });
      }
      return json(200, state.session);
    }

    if (method !== 'GET' && headers.get('X-CSRF-Token') !== (state.session?.csrf_token ?? '')) {
      return json(403, { error: { code: 'forbidden', message: 'missing or invalid CSRF token' } });
    }

    if (path === '/v1/agents' && method === 'GET') return json(200, state.agents);
    if (path === '/v1/conversations' && method === 'GET') {
      // Like the daemon: q matches title or agent name; limit/cursor page the list and the
      // next cursor travels in X-Next-Cursor. Without limit and cursor the whole list comes back.
      // Same fold as the daemon: lowercase and the accents of pt-BR/es/fr dropped.
      const fold = (value: string) =>
        value
          .toLowerCase()
          .replace(/[áàâãä]/g, 'a')
          .replace(/[éèêë]/g, 'e')
          .replace(/[íìîï]/g, 'i')
          .replace(/[óòôõö]/g, 'o')
          .replace(/[úùûü]/g, 'u')
          .replace(/ç/g, 'c')
          .replace(/ñ/g, 'n');
      const needle = fold((url.searchParams.get('q') ?? '').trim());
      const matching = state.conversations.filter(
        (c) => needle === '' || fold(c.title).includes(needle) || fold(c.agent_name ?? '').includes(needle),
      );
      const rawLimit = url.searchParams.get('limit');
      const cursor = url.searchParams.get('cursor');
      if (rawLimit === null && cursor === null) return json(200, matching);
      const limit = rawLimit === null ? 50 : Number(rawLimit);
      if (!Number.isInteger(limit) || limit < 1 || limit > 200) {
        return json(400, { error: { code: 'invalid_input', message: 'invalid limit' } });
      }
      let start = 0;
      if (cursor !== null && cursor !== '') {
        const afterId = cursor.startsWith('after:') ? cursor.slice('after:'.length) : null;
        const at = matching.findIndex((c) => c.id === afterId);
        if (afterId === null || at === -1) {
          return json(400, { error: { code: 'invalid_input', message: 'invalid cursor' } });
        }
        start = at + 1;
      }
      const page = matching.slice(start, start + limit);
      const more = start + limit < matching.length;
      return new Response(JSON.stringify(page), {
        status: 200,
        headers: {
          'Content-Type': 'application/json',
          ...(more && page.length > 0 ? { 'X-Next-Cursor': `after:${page[page.length - 1]?.id}` } : {}),
        },
      });
    }
    const organizeMatch = /^\/v1\/conversations\/([^/]+)$/.exec(path);
    if (organizeMatch && method === 'PATCH') {
      const id = organizeMatch[1];
      const index = state.conversations.findIndex((c) => c.id === id);
      if (index === -1) return json(404, { error: { code: 'not_found', message: 'conversation not found' } });
      const patch = (calls.at(-1)?.body ?? {}) as { pinned?: boolean; archived?: boolean; read?: boolean };
      const current = state.conversations[index];
      if (!current) return json(404, { error: { code: 'not_found', message: 'conversation not found' } });
      const updated: Conversation = {
        ...current,
        ...(patch.pinned === undefined ? {} : { pinned: patch.pinned }),
        ...(patch.archived === undefined ? {} : { archived: patch.archived }),
        ...(patch.read === true ? { unread: 0, last_read_at: '2026-12-21T12:00:00Z' } : {}),
      };
      state.conversations = state.conversations.map((c, i) => (i === index ? updated : c));
      return json(200, updated);
    }
    if (path === '/v1/conversations' && method === 'POST') {
      const input = body as { agent_id?: string; title?: string } | undefined;
      const created = conversationFixture({
        id: `conv-${state.conversations.length + 1}`,
        title: input?.title?.trim() || 'Conversa',
      });
      state.conversations = [...state.conversations, created];
      state.messages[created.id] = [];
      return json(201, created);
    }
    const messagesMatch = /^\/v1\/conversations\/([^/]+)\/messages$/.exec(path);
    if (messagesMatch !== null) {
      const id = decodeURIComponent(messagesMatch[1]);
      if (method === 'GET') return json(200, state.messages[id] ?? []);
      const message = messageFixture({
        id: `msg-${(state.messages[id]?.length ?? 0) + 1}`,
        conversation_id: id,
        body: (body as { body?: string } | undefined)?.body ?? '',
        author_kind: 'person',
      });
      const run = runFixture({
        id: `run-${Object.keys(state.runs).length + 1}`,
        conversation_id: id,
        source_message_id: message.id,
        ...state.sendRun,
      });
      state.messages[id] = [...(state.messages[id] ?? []), message];
      state.runs[run.id] = run;
      return json(201, { message, run });
    }
    const stopMatch = /^\/v1\/runs\/([^/]+)\/stop$/.exec(path);
    if (stopMatch !== null) {
      const id = decodeURIComponent(stopMatch[1]);
      const run = state.runs[id];
      if (run !== undefined) state.runs[id] = { ...run, status: 'stopped' };
      return new Response(null, { status: 204 });
    }
    const retryMatch = /^\/v1\/runs\/([^/]+)\/retry$/.exec(path);
    if (retryMatch !== null) {
      const run = runFixture({ id: `run-retry-${Date.now()}` });
      state.runs[run.id] = run;
      return json(201, run);
    }
    const runMatch = /^\/v1\/runs\/([^/]+)$/.exec(path);
    if (runMatch !== null) {
      const run = state.runs[decodeURIComponent(runMatch[1])];
      if (run === undefined) return json(404, { error: { code: 'not_found', message: 'run not found' } });
      return json(200, run);
    }
    if (path === '/v1/approvals') {
      const status = url.searchParams.get('status');
      const list = status === null ? state.approvals : state.approvals.filter((item) => item.status === status);
      return json(200, list);
    }
    const decideMatch = /^\/v1\/approvals\/([^/]+)\/decide$/.exec(path);
    if (decideMatch !== null) {
      const id = decodeURIComponent(decideMatch[1]);
      const current = state.approvals.find((item) => item.id === id);
      if (current === undefined) return json(404, { error: { code: 'not_found', message: 'approval not found' } });
      const decision = (body as { decision?: string } | undefined)?.decision;
      const decided = {
        ...current,
        status: decision === 'approve' ? 'approved' : 'denied',
        outcome: 'not_run',
      } as Approval;
      state.approvals = state.approvals.map((item) => (item.id === id ? decided : item));
      return json(200, decided);
    }
    if (path === '/v1/routines' && method === 'GET') return json(200, state.routines);
    if (path === '/v1/routines' && method === 'POST') {
      const created = routineFixture({
        id: `routine-${state.routines.length + 1}`,
        name: (body as { name?: string } | undefined)?.name ?? 'Planejar meu dia',
        schedule: (body as { schedule?: string } | undefined)?.schedule ?? '0 8 * * *',
      });
      state.routines = [...state.routines, created];
      state.occurrences[created.id] = [];
      return json(201, created);
    }
    const routinePatch = /^\/v1\/routines\/([^/]+)$/.exec(path);
    if (routinePatch !== null && method === 'PATCH') {
      const id = decodeURIComponent(routinePatch[1]);
      const current = state.routines.find((item) => item.id === id);
      if (current === undefined) return json(404, { error: { code: 'not_found', message: 'routine not found' } });
      const updated = { ...current, ...(body as object) } as Routine;
      state.routines = state.routines.map((item) => (item.id === id ? updated : item));
      return json(200, updated);
    }
    const runNow = /^\/v1\/routines\/([^/]+)\/run$/.exec(path);
    if (runNow !== null) {
      const id = decodeURIComponent(runNow[1]);
      const occurrence = occurrenceFixture({ id: `occ-${Date.now()}`, status: 'pending' });
      state.occurrences[id] = [occurrence, ...(state.occurrences[id] ?? [])];
      return json(202, occurrence);
    }
    const routineRuns = /^\/v1\/routines\/([^/]+)\/runs$/.exec(path);
    if (routineRuns !== null) return json(200, state.occurrences[decodeURIComponent(routineRuns[1])] ?? []);
    if (path === '/v1/usage') return json(200, state.usage);

    return json(404, { error: { code: 'not_found', message: `no route ${method} ${path}` } });
  };

  return { state, calls, fetch: handler as typeof fetch };
}
