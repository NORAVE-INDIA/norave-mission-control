import { useRef } from "react";

/**
 * Gives the Idempotency-Key for a request. The same body gets the same key, so a retry after a
 * lost connection or a double click never writes twice. A changed body gets a new key, so the
 * server never answers a changed request with the old result.
 */
export function useRequestKey() {
  const last = useRef<{ body: string; key: string } | null>(null);
  return (body: unknown) => {
    const text = JSON.stringify(body);
    if (!last.current || last.current.body !== text) last.current = { body: text, key: crypto.randomUUID() };
    return last.current.key;
  };
}
