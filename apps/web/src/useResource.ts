import { useCallback, useEffect, useRef, useState, type Dispatch, type SetStateAction } from 'react';

/**
 * useResource loads data and exposes explicit loading/error states (#187/#205). A stale
 * response never overwrites a newer one: each load carries a generation number.
 */
export interface Resource<T> {
  data: T | null;
  loading: boolean;
  error: unknown;
  refresh: () => void;
  setData: Dispatch<SetStateAction<T | null>>;
}

export function useResource<T>(load: () => Promise<T>, deps: readonly unknown[], intervalMs?: number): Resource<T> {
  const [data, setData] = useState<T | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [tick, setTick] = useState(0);
  const generation = useRef(0);
  const alive = useRef(true);

  const refresh = useCallback(() => setTick((value) => value + 1), []);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  // biome-ignore lint/correctness/useExhaustiveDependencies: deps are the caller's explicit reload triggers.
  useEffect(() => {
    const current = generation.current + 1;
    generation.current = current;
    setLoading(true);
    load()
      .then((value) => {
        if (!alive.current || generation.current !== current) return;
        setData(value);
        setError(null);
      })
      .catch((err: unknown) => {
        if (!alive.current || generation.current !== current) return;
        setError(err);
      })
      .finally(() => {
        if (!alive.current || generation.current !== current) return;
        setLoading(false);
      });
  }, [tick, ...deps]);

  useEffect(() => {
    if (intervalMs === undefined) return;
    const id = window.setInterval(refresh, intervalMs);
    return () => window.clearInterval(id);
  }, [intervalMs, refresh]);

  return { data, loading, error, refresh, setData };
}
