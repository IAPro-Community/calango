import { describe, expect, it, vi } from 'vitest';
import { openEventStream, upsertMessage } from './events';
import { messageFixture } from './test/fakeApi';

class FakeSocket {
  onopen: (() => void) | null = null;
  onmessage: ((event: MessageEvent<string>) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  closed = false;
  constructor(readonly url: string) {}
  close(): void {
    this.closed = true;
  }
  open(): void {
    this.onopen?.();
  }
  fail(): void {
    this.onclose?.();
  }
  send(frame: unknown): void {
    this.onmessage?.({ data: JSON.stringify(frame) } as MessageEvent<string>);
  }
}

describe('upsertMessage', () => {
  it('substitui pelo id e não duplica a mesma mensagem', () => {
    const first = messageFixture({ id: 'a', created_at: '2026-11-29T09:00:00Z' });
    const second = messageFixture({ id: 'b', created_at: '2026-11-29T09:00:01Z', author_kind: 'agent' });
    const list = upsertMessage(upsertMessage([], second), first);
    expect(list.map((message) => message.id)).toEqual(['a', 'b']);

    const again = upsertMessage(list, { ...first, body: 'editada' });
    expect(again).toHaveLength(2);
    expect(again[0].body).toBe('editada');
  });

  it('ordena por data de criação', () => {
    const late = messageFixture({ id: 'late', created_at: '2026-11-29T10:00:00Z' });
    const early = messageFixture({ id: 'early', created_at: '2026-11-29T08:00:00Z' });
    expect(upsertMessage([late], early).map((message) => message.id)).toEqual(['early', 'late']);
  });
});

describe('openEventStream', () => {
  function harness() {
    const sockets: FakeSocket[] = [];
    const timers: { run: () => void; ms: number }[] = [];
    const states: string[] = [];
    let resyncs = 0;
    const stream = openEventStream({
      createSocket: (url) => {
        const socket = new FakeSocket(url);
        sockets.push(socket);
        return socket as unknown as WebSocket;
      },
      schedule: (run, ms) => {
        timers.push({ run, ms });
        return () => {};
      },
      onState: (state) => states.push(state),
      onEvent: () => {},
      onResync: () => {
        resyncs += 1;
      },
    });
    return { stream, sockets, timers, states, resyncs: () => resyncs };
  }

  it('conecta no mesmo host e ressincroniza a cada abertura', () => {
    const h = harness();
    expect(h.sockets[0]?.url).toBe('ws://localhost:3000/v1/events');
    h.sockets[0].open();
    expect(h.states).toEqual(['connecting', 'open']);
    expect(h.resyncs()).toBe(1);

    h.sockets[0].fail();
    h.timers[0].run();
    h.sockets[1].open();
    expect(h.resyncs()).toBe(2);
    expect(h.states.at(-1)).toBe('open');
  });

  it('cresce o intervalo entre tentativas e para ao fechar', () => {
    const h = harness();
    h.sockets[0].fail();
    expect(h.timers[0]?.ms).toBe(1_000);
    expect(h.states.at(-1)).toBe('reconnecting');
    h.timers[0].run();
    h.sockets[1].fail();
    expect(h.timers[1]?.ms).toBe(2_000);
    h.timers[1].run();
    h.sockets[2].fail();
    expect(h.timers[2]?.ms).toBe(4_000);

    h.stream.close();
    // O socket que caiu já saiu do ar; fechar não deve abrir outro nem reagendar.
    const socketsBefore = h.sockets.length;
    h.stream.close();
    expect(h.sockets).toHaveLength(socketsBefore);
    expect(h.states.at(-1)).toBe('closed');
  });

  it('descarta frame inválido sem quebrar o stream', () => {
    const events: unknown[] = [];
    const sockets: FakeSocket[] = [];
    openEventStream({
      createSocket: (url) => {
        const socket = new FakeSocket(url);
        sockets.push(socket);
        return socket as unknown as WebSocket;
      },
      schedule: () => () => {},
      onState: () => {},
      onEvent: (frame) => events.push(frame),
      onResync: () => {},
    });
    sockets[0].onmessage?.({ data: 'not-json' } as MessageEvent<string>);
    sockets[0].send({ type: 'message.created', data: { id: 'm' } });
    expect(events).toHaveLength(1);
  });
});

describe('eventsUrl', () => {
  it('usa wss quando a página é https', async () => {
    const { eventsUrl } = await import('./events');
    expect(eventsUrl({ protocol: 'https:', host: 'calango.example' })).toBe('wss://calango.example/v1/events');
    expect(eventsUrl({ protocol: 'http:', host: '127.0.0.1:7317' })).toBe('ws://127.0.0.1:7317/v1/events');
  });
});

describe('guard de teste', () => {
  it('mantém o vi disponível para spies', () => {
    const spy = vi.fn();
    spy();
    expect(spy).toHaveBeenCalledOnce();
  });
});
