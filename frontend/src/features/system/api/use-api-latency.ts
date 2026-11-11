"use client";

import { useEffect, useRef, useState } from "react";

import { env } from "@/lib/env";

export type LatencyPoint = { time: number; value: number };

type Options = { intervalMs?: number; maxPoints?: number };

export type ApiLatency = {
  points: LatencyPoint[];
  latest: number | null;
  average: number | null;
  online: boolean | null; // null until the first answer
};

/**
 * Times a call to the API's /healthz every few seconds, from this browser.
 * /healthz never touches the database, so this can run all day without
 * waking Neon. Pauses while the tab is hidden; stops when the view closes.
 */
export function useApiLatency({ intervalMs = 2000, maxPoints = 60 }: Options = {}): ApiLatency {
  const [state, setState] = useState<ApiLatency>({ points: [], latest: null, average: null, online: null });
  const inFlight = useRef<AbortController | null>(null);

  useEffect(() => {
    let stopped = false;
    const url = new URL("/healthz", env.NEXT_PUBLIC_API_URL).toString();

    async function sample() {
      if (stopped || document.hidden || inFlight.current) return;
      const ctrl = new AbortController();
      inFlight.current = ctrl;
      const timer = setTimeout(() => ctrl.abort(), 4000);
      const start = performance.now();
      let ok = false;
      try {
        const res = await fetch(url, { cache: "no-store", signal: ctrl.signal });
        ok = res.ok;
      } catch {
        ok = false;
      } finally {
        clearTimeout(timer);
        inFlight.current = null;
      }
      if (stopped) return;
      const ms = performance.now() - start;
      setState((prev) => {
        if (!ok) return { ...prev, online: false };
        const points = [...prev.points, { time: Date.now() / 1000, value: ms }].slice(-maxPoints);
        const average = points.reduce((sum, p) => sum + p.value, 0) / points.length;
        return { points, latest: ms, average, online: true };
      });
    }

    void sample();
    const id = setInterval(() => void sample(), intervalMs);
    const onVisible = () => {
      if (!document.hidden) void sample();
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      stopped = true;
      clearInterval(id);
      document.removeEventListener("visibilitychange", onVisible);
      inFlight.current?.abort();
    };
  }, [intervalMs, maxPoints]);

  return state;
}
