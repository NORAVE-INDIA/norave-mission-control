import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ALL_KEYS, liveAddress, readNote, retryAfter } from "./live";
import { LiveUpdates } from "./live-updates";

class FakeSocket {
  static all: FakeSocket[] = [];
  static OPEN = 1;
  readyState = 0;
  sent: string[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((e: { data: unknown }) => void) | null = null;
  onclose: (() => void) | null = null;
  constructor(readonly url: string) {
    FakeSocket.all.push(this);
  }
  send(d: string) {
    this.sent.push(d);
  }
  close() {
    this.readyState = 3;
    this.onclose?.();
  }
  open() {
    this.readyState = 1;
    this.onopen?.();
  }
}

describe("live rules", () => {
  it("reads only known notes", () => {
    expect(readNote('{"topic":"orders","ref":"NRV-1002"}')).toEqual({ topic: "orders", ref: "NRV-1002" });
    expect(readNote('{"topic":"secrets"}')).toBeNull();
    expect(readNote("pong")).toBeNull();
    expect(readNote("not json")).toBeNull();
  });

  it("opens /live on the site, nothing on a local run unless an address is given", () => {
    expect(liveAddress({ protocol: "https:", host: "mc.example", hostname: "mc.example" })).toBe("wss://mc.example/live");
    expect(liveAddress({ protocol: "http:", host: "localhost:3200", hostname: "localhost" })).toBeNull();
    expect(liveAddress({ protocol: "http:", host: "localhost:3200", hostname: "localhost" }, "ws://127.0.0.1:8787/x")).toBe("ws://127.0.0.1:8787/x");
  });

  it("waits longer after each drop, at most 30 seconds", () => {
    expect([0, 1, 2, 5, 9].map(retryAfter)).toEqual([1000, 2000, 4000, 30_000, 30_000]);
  });
});

describe("LiveUpdates", () => {
  let qc: QueryClient;
  let invalidated: string[];
  beforeEach(() => {
    vi.useFakeTimers();
    FakeSocket.all = [];
    vi.stubGlobal("WebSocket", FakeSocket);
    Object.defineProperty(window, "location", { value: { protocol: "https:", host: "mc.example", hostname: "mc.example" }, configurable: true });
    qc = new QueryClient();
    invalidated = [];
    vi.spyOn(qc, "invalidateQueries").mockImplementation((f) => {
      invalidated.push(((f as { queryKey: string[] }).queryKey ?? []).join("/"));
      return Promise.resolve();
    });
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  const show = () => render(<QueryClientProvider client={qc}><LiveUpdates /></QueryClientProvider>);

  it("a note reloads exactly its screens, and nothing is asked for on a timer", () => {
    show();
    const ws = FakeSocket.all[0];
    expect(ws.url).toBe("wss://mc.example/live");
    act(() => ws.open());
    act(() => ws.onmessage?.({ data: '{"topic":"orders","ref":"NRV-1002"}' }));
    expect(invalidated).toEqual(["orders", "news", "batches", "people", "finance/invoices", "delivery", "dashboard"]);
    invalidated = [];
    act(() => void vi.advanceTimersByTime(10 * 60_000));
    expect(invalidated).toEqual([]);
    expect(ws.sent.every((s) => s === "ping")).toBe(true);
  });

  it("comes back after a drop and catches up once", () => {
    show();
    act(() => FakeSocket.all[0].open());
    act(() => FakeSocket.all[0].close());
    act(() => void vi.advanceTimersByTime(1000));
    expect(FakeSocket.all).toHaveLength(2);
    act(() => FakeSocket.all[1].open());
    expect(invalidated.sort()).toEqual(ALL_KEYS.map((k) => k.join("/")).sort());
  });

  it("a tab that keeps failing rests, and tries again when looked at", () => {
    show();
    for (let i = 0; i < 5; i++) {
      act(() => FakeSocket.all[FakeSocket.all.length - 1].close());
      act(() => void vi.advanceTimersByTime(30_000));
    }
    const before = FakeSocket.all.length;
    act(() => FakeSocket.all[before - 1].close());
    act(() => void vi.advanceTimersByTime(10 * 60_000));
    expect(FakeSocket.all).toHaveLength(before);
    Object.defineProperty(document, "visibilityState", { value: "visible", configurable: true });
    act(() => void document.dispatchEvent(new Event("visibilitychange")));
    expect(FakeSocket.all).toHaveLength(before + 1);
  });

  it("closes the connection when the app is left", () => {
    const { unmount } = show();
    act(() => FakeSocket.all[0].open());
    unmount();
    act(() => void vi.advanceTimersByTime(60_000));
    expect(FakeSocket.all).toHaveLength(1);
    expect(FakeSocket.all[0].readyState).toBe(3);
  });
});
