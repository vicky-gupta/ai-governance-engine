import { useCallback, useEffect, useState } from "react";

// useLoad runs an API call when the page opens (and when deps change) and
// keeps its result, error and loading state. reload() runs it again.
export function useLoad<T>(load: () => Promise<T>, deps: unknown[] = []) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const run = useCallback(() => {
    let cancelled = false; // ignore a slow answer that arrives after a newer request
    setLoading(true);
    setError(null);
    load()
      .then((d) => !cancelled && setData(d))
      .catch((e: unknown) => !cancelled && setError(e instanceof Error ? e.message : String(e)))
      .finally(() => !cancelled && setLoading(false));
    return () => {
      cancelled = true;
    };
  }, deps);

  useEffect(run, [run]);
  return { data, error, loading, reload: run };
}
