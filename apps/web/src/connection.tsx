import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import {
  type ConnectionState,
  type EventFrame,
  type EventStream,
  type EventStreamOptions,
  openEventStream,
} from './events';

export interface ConnectionValue {
  state: ConnectionState;
  /** Increments on every handshake (first connection and reconnections). */
  epoch: number;
  /** subscribe receives every streamed event; the listener is dropped on unmount. */
  subscribe: (listener: (frame: EventFrame) => void) => () => void;
}

const ConnectionContext = createContext<ConnectionValue | null>(null);

/**
 * ConnectionProvider owns the single WebSocket of the app (#205). Screens subscribe to
 * events and reload from REST when `epoch` changes, so a reconnect never duplicates a
 * message: the hub does not replay.
 */
export function ConnectionProvider({
  children,
  openStream = openEventStream,
}: {
  children: ReactNode;
  /** Tests inject a fake stream; production uses the real WebSocket. */
  openStream?: (options: EventStreamOptions) => EventStream;
}) {
  const [state, setState] = useState<ConnectionState>('connecting');
  const [epoch, setEpoch] = useState(0);
  const listeners = useRef(new Set<(frame: EventFrame) => void>());

  useEffect(() => {
    const stream = openStream({
      onState: setState,
      onEvent: (frame) => {
        for (const listener of listeners.current) listener(frame);
      },
      onResync: () => setEpoch((value) => value + 1),
    });
    return () => stream.close();
  }, [openStream]);

  const subscribe = useCallback((listener: (frame: EventFrame) => void) => {
    listeners.current.add(listener);
    return () => {
      listeners.current.delete(listener);
    };
  }, []);

  const value = useMemo<ConnectionValue>(() => ({ state, epoch, subscribe }), [state, epoch, subscribe]);
  return <ConnectionContext.Provider value={value}>{children}</ConnectionContext.Provider>;
}

export function useConnection(): ConnectionValue {
  const value = useContext(ConnectionContext);
  if (value === null) {
    throw new Error('useConnection must be used inside ConnectionProvider');
  }
  return value;
}

/** useStreamEvents subscribes a handler for the life of the component. */
export function useStreamEvents(handler: (frame: EventFrame) => void): void {
  const { subscribe } = useConnection();
  const latest = useRef(handler);
  latest.current = handler;
  useEffect(
    () =>
      subscribe((frame) => {
        latest.current(frame);
      }),
    [subscribe],
  );
}
