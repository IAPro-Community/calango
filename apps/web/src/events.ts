import type { Message, Run, RunDetail } from '@calango/sdk-ts';

/**
 * Eventos do daemon (#205). O hub não reenvia nada: depois de reconectar, quem consome
 * recarrega o estado por REST e funde por id, então nenhuma mensagem aparece duas vezes.
 */
export type ConnectionState = 'connecting' | 'open' | 'reconnecting' | 'closed';

export interface EventFrame {
  type: string;
  data: unknown;
}

export interface EventStreamOptions {
  onEvent: (frame: EventFrame) => void;
  onState: (state: ConnectionState) => void;
  /** Called after every successful handshake, including reconnects, to reload state. */
  onResync: () => void;
  createSocket?: (url: string) => WebSocket;
  schedule?: (run: () => void, ms: number) => () => void;
  now?: () => number;
}

const BACKOFF_BASE = 1_000;
const BACKOFF_MAX = 15_000;

/** eventsUrl builds the same-origin WebSocket URL of /v1/events. */
export function eventsUrl(loc: Pick<Location, 'protocol' | 'host'>): string {
  const scheme = loc.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${scheme}//${loc.host}/v1/events`;
}

export interface EventStream {
  close: () => void;
  /** Current retry delay, for the visible reconnection state. */
  attempts: () => number;
}

/** openEventStream keeps a WebSocket alive with bounded exponential backoff. */
export function openEventStream(options: EventStreamOptions): EventStream {
  const create = options.createSocket ?? ((url: string) => new WebSocket(url));
  const schedule =
    options.schedule ??
    ((run, ms) => {
      const id = window.setTimeout(run, ms);
      return () => window.clearTimeout(id);
    });
  let socket: WebSocket | null = null;
  let cancelTimer: (() => void) | null = null;
  let attempt = 0;
  let closed = false;

  function connect(): void {
    if (closed) return;
    options.onState(attempt === 0 ? 'connecting' : 'reconnecting');
    let next: WebSocket;
    try {
      next = create(eventsUrl(window.location));
    } catch {
      retry();
      return;
    }
    socket = next;
    next.onopen = () => {
      if (closed) return;
      attempt = 0;
      options.onState('open');
      options.onResync();
    };
    next.onmessage = (event: MessageEvent<string>) => {
      try {
        const frame = JSON.parse(event.data) as EventFrame;
        if (typeof frame.type === 'string') options.onEvent(frame);
      } catch {
        // Um frame inválido é descartado; o próximo resync corrige o estado.
      }
    };
    next.onerror = () => {
      // onclose runs next; nothing to do here.
    };
    next.onclose = () => {
      socket = null;
      if (closed) return;
      retry();
    };
  }

  function retry(): void {
    if (closed) return;
    attempt += 1;
    const delay = Math.min(BACKOFF_MAX, BACKOFF_BASE * 2 ** (attempt - 1));
    options.onState('reconnecting');
    cancelTimer = schedule(() => {
      cancelTimer = null;
      connect();
    }, delay);
  }

  connect();

  return {
    close() {
      closed = true;
      cancelTimer?.();
      cancelTimer = null;
      const current = socket;
      socket = null;
      if (current !== null) {
        current.onclose = null;
        current.close();
      }
      options.onState('closed');
    },
    attempts: () => attempt,
  };
}

/** upsertMessage inserts or replaces a message by id, ordered by creation time. */
export function upsertMessage(list: readonly Message[], message: Message): Message[] {
  const index = list.findIndex((item) => item.id === message.id);
  const next = index === -1 ? [...list, message] : list.map((item) => (item.id === message.id ? message : item));
  return next.sort((a, b) => {
    const byTime = a.created_at.localeCompare(b.created_at);
    return byTime !== 0 ? byTime : a.id.localeCompare(b.id);
  });
}

/** isRunFrame narrows an event payload to a run. */
export function isRun(data: unknown): data is Run {
  return (
    typeof data === 'object' &&
    data !== null &&
    'id' in data &&
    'status' in data &&
    typeof (data as Run).id === 'string' &&
    typeof (data as Run).status === 'string'
  );
}

/** isMessage narrows an event payload to a message. */
export function isMessage(data: unknown): data is Message {
  return (
    typeof data === 'object' &&
    data !== null &&
    'conversation_id' in data &&
    'author_kind' in data &&
    typeof (data as Message).conversation_id === 'string'
  );
}

/** applyRunFrame updates a run detail when the frame belongs to it. */
export function applyRunFrame(detail: RunDetail | null, run: Run): RunDetail | null {
  if (detail === null || detail.id !== run.id) return detail;
  return { ...detail, ...run };
}
