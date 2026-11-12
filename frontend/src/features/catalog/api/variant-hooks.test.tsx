import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useMovements, usePriceHistory } from "./variant-hooks";

afterEach(() => vi.unstubAllGlobals());

const wrap = () => {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const Wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
  return Wrapper;
};

function stubLog() {
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string) => {
      const who = url.includes("/variants/b/") ? 2 : 1;
      return new Promise<Response>((resolve) => setTimeout(() => resolve(new Response(JSON.stringify({ items: [{ id: who, delta: 1, reason: "restock", actor: "a", created_at: "x" }], total: 1, stock_on_hand: 1, reserved: 0, available: 1 }), { status: 200 })), 20));
    }),
  );
}

describe("variant history queries", () => {
  it("never show the last variant's stock log while the next one loads", async () => {
    stubLog();
    const { result, rerender } = renderHook(({ id }) => useMovements(id, 1, 20), { wrapper: wrap(), initialProps: { id: "a" } });
    await waitFor(() => expect(result.current.data?.items[0].id).toBe(1));
    rerender({ id: "b" });
    expect(result.current.data).toBeUndefined();
    await waitFor(() => expect(result.current.data?.items[0].id).toBe(2));
  });

  it("never show the last variant's price history while the next one loads", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) => new Promise<Response>((resolve) => setTimeout(() => resolve(new Response(JSON.stringify({ items: [{ id: url.includes("/b/") ? "pb" : "pa", kind: "regular", price_paise: 1, mrp_paise: 1, starts_at: "x", status: "current", created_at: "x" }], total: 1 }), { status: 200 })), 20))),
    );
    const { result, rerender } = renderHook(({ id }) => usePriceHistory(id, 1, 20), { wrapper: wrap(), initialProps: { id: "a" } });
    await waitFor(() => expect(result.current.data?.items[0].id).toBe("pa"));
    rerender({ id: "b" });
    expect(result.current.data).toBeUndefined();
    await waitFor(() => expect(result.current.data?.items[0].id).toBe("pb"));
  });
});
