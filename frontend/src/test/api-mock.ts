import { vi } from "vitest";

/** A fetch that answers by address, for component tests. Each answer is [status, body]. */
export type Reply = [number, unknown];
export type Route = (url: string, init: RequestInit) => Reply | Promise<Reply | undefined> | undefined;

export function stubApi(routes: Route[]) {
  const calls: { url: string; init: RequestInit }[] = [];
  const fetchMock = vi.fn(async (input: string | URL, init: RequestInit = {}) => {
    const url = String(input);
    calls.push({ url, init });
    for (const r of routes) {
      const out = await r(url, init);
      if (out) return new Response(out[0] === 204 ? null : JSON.stringify(out[1]), { status: out[0] });
    }
    return new Response(JSON.stringify({ error: { code: "NOT_FOUND", message: "No such test route." } }), { status: 404 });
  });
  vi.stubGlobal("fetch", fetchMock);
  return { calls, fetchMock };
}

export const error = (status: number, code: string, message: string, fields?: Record<string, unknown>): Reply => [status, { error: { code, message, fields } }];

export function headerOf(init: RequestInit, name: string): string | undefined {
  return (init.headers as Record<string, string>)[name];
}
