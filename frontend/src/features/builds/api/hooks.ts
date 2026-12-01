"use client";

import { type QueryClient, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import type { z } from "zod";

import { buildKeys } from "./keys";
import { type JobLog, type Overview, type Repo, jobsSchema, logSchema, macSchema, overviewSchema } from "./schemas";

/*
 * Nothing here polls. The page loads each piece once, then /api/builds/stream pushes news: the
 * server asks GitHub only when the Mac's runner does something. Each push refreshes just the
 * open run and log that changed. A hidden tab drops the stream and catches up when shown again.
 */

async function get<T>(query: string, schema: z.ZodType<T>, signal: AbortSignal): Promise<T> {
  const res = await fetch(`/api/builds${query}`, { cache: "no-store", signal: AbortSignal.any([signal, AbortSignal.timeout(15_000)]) });
  const body: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    const message = (body as { error?: { message?: string } } | null)?.error?.message;
    throw new Error(message ?? "The builds could not be loaded.");
  }
  return schema.parse(body);
}

const pushed = { staleTime: Infinity, refetchOnWindowFocus: false } as const;

/** Latest runs of both apps and whether the Mac's runner is online. */
export function useBuilds() {
  return useQuery({ queryKey: buildKeys.lists(), queryFn: ({ signal }) => get("", overviewSchema, signal), ...pushed });
}

/** The jobs and steps of one run. Refreshed by the stream while the run changes. */
export function useRunJobs(repo: Repo | undefined, run: number | undefined) {
  return useQuery({
    queryKey: buildKeys.detail(repo ?? "mc", run ?? 0),
    queryFn: ({ signal }) => get(`?repo=${repo}&run=${run}`, jobsSchema, signal),
    enabled: Boolean(repo && run),
    ...pushed,
  });
}

/**
 * One job's log, split into steps. A finished job's comes from GitHub; a job running on the team Mac
 * is read live on the Mac (`live` is its name), refreshed whenever the stream says new lines arrived.
 */
export function useJobLog(repo: Repo, job: number | undefined, finished: boolean, live: string | null) {
  return useQuery({
    queryKey: buildKeys.log(repo, job ?? 0),
    queryFn: ({ signal }) => get(`?repo=${repo}&job=${job}${!finished && live ? `&live=${encodeURIComponent(live)}` : ""}`, logSchema, signal),
    enabled: Boolean(job) && (finished || Boolean(live)),
    ...pushed,
  });
}

/** Live logs on screen: asked for again when the running job printed new lines or moved on. */
function refreshLive(client: QueryClient) {
  void client.invalidateQueries({ queryKey: [...buildKeys.all, "log"], predicate: (q) => Boolean((q.state.data as JobLog | undefined)?.live) });
}

/**
 * Stops a run that is still going, or ("restart") cancels a stuck one and runs it again. The live
 * stream then shows the change. A restart waits for GitHub to stop the old run, so it may take a minute.
 */
export function useRunAction(action: "cancel" | "restart" | "retry") {
  return useMutation({
    mutationFn: async ({ repo, run }: { repo: Repo; run: number }) => {
      const query = `?repo=${repo}&run=${run}${action === "cancel" ? "" : `&action=${action}`}`;
      let res: Response;
      try {
        res = await fetch(`/api/builds${query}`, { method: "POST", signal: AbortSignal.timeout(action === "restart" ? 90_000 : 15_000) });
      } catch {
        throw new Error("Mission Control's server did not answer. Check that it is still running, then try again.");
      }
      if (!res.ok) {
        const body = (await res.json().catch(() => null)) as { error?: { message?: string } } | null;
        const fallback = { cancel: "The build could not be cancelled.", restart: "The build could not be started again.", retry: "The failed jobs could not be re-run." };
        throw new Error(body?.error?.message ?? fallback[action]);
      }
    },
  });
}

/** This Mac's CPU, memory and disk: read once, then pushed every few seconds by the stream. */
export function useMacStats() {
  return useQuery({ queryKey: buildKeys.mac(), queryFn: ({ signal }) => get("?mac=1", macSchema, signal), ...pushed });
}

/** Which runs changed between two snapshots: still running, or finished or moved on since. */
export function changedRuns(before: Overview | undefined, after: Overview): Set<string> {
  const was = new Map(before?.runs.map((r) => [`${r.repo}-${r.id}`, r.updatedAt]));
  return new Set(after.runs.filter((r) => r.status !== "completed" || was.get(`${r.repo}-${r.id}`) !== r.updatedAt).map((r) => `${r.repo}-${r.id}`));
}

function onBuilds(client: QueryClient, next: Overview) {
  const changed = changedRuns(client.getQueryData<Overview>(buildKeys.lists()), next);
  client.setQueryData(buildKeys.lists(), next);
  // Jobs that came with the update are put straight in place; only changed runs without them are asked for.
  for (const [k, jobs] of Object.entries(next.jobs ?? {})) {
    const [repo, id] = [k.slice(0, k.lastIndexOf("-")), Number(k.slice(k.lastIndexOf("-") + 1))];
    if (repo === "mc" || repo === "store") client.setQueryData(buildKeys.detail(repo, id), { jobs });
    changed.delete(k);
  }
  if (changed.size === 0) return;
  // Only the open run's jobs and a log GitHub was still storing are asked for again.
  void client.invalidateQueries({ queryKey: buildKeys.details(), predicate: (q) => changed.has(`${String(q.queryKey[2])}-${String(q.queryKey[3])}`) });
  // A log GitHub was still storing, and live logs (the job may have just finished: GitHub's full log replaces it).
  void client.invalidateQueries({
    queryKey: [...buildKeys.all, "log"],
    predicate: (q) => {
      const log = q.state.data as JobLog | undefined;
      return Boolean(log && !log.ready && (log.live || log.notes.length === 0));
    },
  });
}

function readEvent(e: Event): unknown {
  try {
    return JSON.parse((e as MessageEvent<string>).data);
  } catch {
    return null; // a broken message is skipped; the next one replaces it
  }
}

/** Listens to the live stream while the tab is shown, and lets go while it is hidden. */
export function useBuildsStream() {
  const client = useQueryClient();
  useEffect(() => {
    let source: EventSource | null = null;
    const open = () => {
      if (source || document.visibilityState !== "visible") return;
      source = new EventSource("/api/builds/stream");
      source.addEventListener("builds", (e) => {
        const next = overviewSchema.safeParse(readEvent(e));
        if (next.success) onBuilds(client, next.data);
      });
      source.addEventListener("log", () => refreshLive(client));
      source.addEventListener("mac", (e) => {
        const next = macSchema.safeParse(readEvent(e));
        if (next.success) client.setQueryData(buildKeys.mac(), next.data);
      });
    };
    const close = () => {
      source?.close();
      source = null;
    };
    const onVisibility = () => (document.visibilityState === "visible" ? open() : close());
    open();
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      document.removeEventListener("visibilitychange", onVisibility);
      close();
    };
  }, [client]);
}
