"use client";

import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";

import { buildKeys } from "./keys";
import { type Repo, jobsSchema, logSchema, overviewSchema } from "./schemas";

// Fast while something builds, slow when all is quiet: GitHub allows 5,000 reads an hour.
const LIVE_MS = 8_000;
const QUIET_MS = 60_000;

async function get<T>(query: string, schema: z.ZodType<T>, signal: AbortSignal): Promise<T> {
  const res = await fetch(`/api/builds${query}`, { cache: "no-store", signal: AbortSignal.any([signal, AbortSignal.timeout(15_000)]) });
  const body: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    const message = (body as { error?: { message?: string } } | null)?.error?.message;
    throw new Error(message ?? "The builds could not be loaded.");
  }
  return schema.parse(body);
}

/** Latest runs of both apps and whether the Mac's runner is online. */
export function useBuilds() {
  return useQuery({
    queryKey: buildKeys.lists(),
    queryFn: ({ signal }) => get("", overviewSchema, signal),
    refetchInterval: (q) => (q.state.data?.runs.some((r) => r.status !== "completed") ? LIVE_MS : QUIET_MS),
    placeholderData: (prev) => prev,
  });
}

/** The jobs and steps of one run, kept fresh while it is still running. */
export function useRunJobs(repo: Repo | undefined, run: number | undefined, live: boolean) {
  return useQuery({
    queryKey: buildKeys.detail(repo ?? "mc", run ?? 0),
    queryFn: ({ signal }) => get(`?repo=${repo}&run=${run}`, jobsSchema, signal),
    enabled: Boolean(repo && run),
    refetchInterval: live ? LIVE_MS : false,
  });
}

/** One finished job's log, split into steps. A finished log never changes, so it loads once. */
export function useJobLog(repo: Repo, job: number | undefined, finished: boolean) {
  return useQuery({
    queryKey: buildKeys.log(repo, job ?? 0),
    queryFn: ({ signal }) => get(`?repo=${repo}&job=${job}`, logSchema, signal),
    enabled: Boolean(job) && finished,
    staleTime: (q) => (q.state.data?.ready ? Infinity : 0),
    refetchInterval: (q) => (q.state.data && !q.state.data.ready ? LIVE_MS : false),
  });
}
