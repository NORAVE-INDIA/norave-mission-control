import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { useBookMany } from "./hooks";

function wrapper({ children }: { children: React.ReactNode }) {
  return <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>{children}</QueryClientProvider>;
}

afterEach(() => vi.unstubAllGlobals());

const orders = [
  { id: "o1", version: 1 },
  { id: "o2", version: 2 },
  { id: "o3", version: 3 },
];

describe("useBookMany (5a3)", () => {
  it("asks again with only the orders left until none are, counting as it goes", async () => {
    const rounds = [
      { orders: [{ id: "o1", booked: true }, { id: "o2", booked: false, code: "NO_BOX", message: "No box." }], left: ["o3"] },
      { orders: [{ id: "o3", booked: true }], left: [] },
    ];
    const { calls } = stubApi([(url) => (url.endsWith("/v1/orders/book-many") ? [200, rounds.shift()] : undefined)]);
    const progress = vi.fn();
    const { result } = renderHook(() => useBookMany(), { wrapper });
    const out = await act(() => result.current.mutateAsync({ orders, onProgress: progress }));
    expect(calls.map((c) => JSON.parse(String(c.init.body)).orders)).toEqual([orders, [{ id: "o3", version: 3 }]]);
    expect(out).toEqual({ results: [{ id: "o1", booked: true }, { id: "o2", booked: false, code: "NO_BOX", message: "No box." }, { id: "o3", booked: true }], left: [], stopped: "" });
    expect(progress.mock.calls).toEqual([[2], [3]]);
  });

  it("stops when Shiprocket can book no more, keeping what is left", async () => {
    const { calls } = stubApi([
      (url) => (url.endsWith("/v1/orders/book-many") ? [200, { orders: [{ id: "o1", booked: false, code: "WALLET_LOW", message: "Low." }], left: ["o2", "o3"], stopped: "Low." }] : undefined),
    ]);
    const { result } = renderHook(() => useBookMany(), { wrapper });
    const out = await act(() => result.current.mutateAsync({ orders }));
    expect(calls).toHaveLength(1);
    expect(out.left).toEqual(["o2", "o3"]);
    expect(out.stopped).toBe("Low.");
  });
});
