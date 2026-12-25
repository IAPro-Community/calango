import { useCallback, useMemo, useRef } from 'react';

/**
 * useOperationKey gives an Idempotency-Key to one operation, not to one render or screen.
 * Repeating the same content keeps the key, so a retry after a lost response does not create
 * a second record. Different content, or a call after finish(), is a new operation.
 */
export function useOperationKey(): { keyFor: (content: unknown) => string; finish: () => void } {
  const operation = useRef<{ content: string; key: string } | null>(null);
  const keyFor = useCallback((content: unknown) => {
    const serialized = JSON.stringify(content);
    if (operation.current?.content !== serialized) {
      operation.current = { content: serialized, key: crypto.randomUUID() };
    }
    return operation.current.key;
  }, []);
  const finish = useCallback(() => {
    operation.current = null;
  }, []);
  return useMemo(() => ({ keyFor, finish }), [keyFor, finish]);
}
