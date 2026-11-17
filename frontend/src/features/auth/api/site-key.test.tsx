import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { env } from "@/lib/env";

import { useTurnstileSiteKey } from "./hooks";

function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={new QueryClient()}>{children}</QueryClientProvider>;
}

afterEach(() => vi.unstubAllGlobals());

describe("useTurnstileSiteKey", () => {
  it("uses the key the server sends once it arrives", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify({ turnstile_site_key: "0xFROMVAULT" }), { status: 200 }))));
    const { result } = renderHook(() => useTurnstileSiteKey(), { wrapper });
    await waitFor(() => expect(result.current.siteKey).toBe("0xFROMVAULT"));
    expect(result.current.ready).toBe(true);
  });

  it("falls back to the built in key and never blocks when the server cannot answer", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.reject(new Error("offline"))));
    const { result } = renderHook(() => useTurnstileSiteKey(), { wrapper });
    await waitFor(() => expect(result.current.ready).toBe(true));
    expect(result.current.siteKey).toBe(env.NEXT_PUBLIC_TURNSTILE_SITE_KEY);
  });

  it("starts with the built in key while the answer is on its way", () => {
    vi.stubGlobal("fetch", vi.fn(() => new Promise(() => undefined)));
    const { result } = renderHook(() => useTurnstileSiteKey(), { wrapper });
    expect(result.current.siteKey).toBe(env.NEXT_PUBLIC_TURNSTILE_SITE_KEY);
    expect(result.current.ready).toBe(false);
  });
});
