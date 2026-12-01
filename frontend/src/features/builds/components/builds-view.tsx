"use client";

import { CircleStop, ExternalLink, Hammer, RotateCcw } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { EmptyState } from "@/components/shared/empty-state";
import { PillGroup } from "@/components/shared/pill-group";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import { useBuilds, useBuildsStream, useRunAction, useRunJobs } from "../api/hooks";
import type { Overview, Repo, Run } from "../api/schemas";
import { STATE_LABEL, ago, isStuck, shortDuration, stateOf } from "../lib/status";
import { JobLogView } from "./job-log";
import { MacPanel } from "./mac-panel";
import { RunGraph } from "./run-graph";
import { APP_LABEL, RunList, RunListSkeleton } from "./run-list";
import { StateIcon } from "./state-icon";

const APPS = [
  { value: "all", label: "Both apps" },
  { value: "mc", label: "Mission Control" },
  { value: "store", label: "Store" },
] as const;

/** A clock for running durations: ticks each second only while something runs. */
function useNow(live: boolean): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!live) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [live]);
  return now;
}

function RunnerStatus({ runner }: { runner: Overview["runner"] | undefined }) {
  const total = runner?.total ?? 1;
  const label = !runner
    ? "Mac runner not found"
    : !runner.online
      ? "Mac offline, builds wait"
      : total > 1
        ? `Mac: ${runner.building ?? 0} of ${total} building`
        : runner.busy
          ? "Mac is building"
          : "Mac online";
  return (
    <span className="inline-flex items-center gap-2 border border-border px-3 py-1.5 text-xs text-foreground">
      <span aria-hidden className={cn("size-2 rounded-full", runner?.online ? (runner.busy ? "bg-foreground" : "bg-success") : "bg-danger")} />
      {label}
    </span>
  );
}

/** Stops a build that is still going, after a plain "are you sure". */
function CancelRun({ run }: { run: Run }) {
  const [open, setOpen] = useState(false);
  const cancel = useRunAction("cancel");
  return (
    <>
      <Button variant="outline" size="sm" className="min-h-11 sm:min-h-0" onClick={() => setOpen(true)}>
        <CircleStop aria-hidden />
        Cancel build
      </Button>
      <ConfirmDialog
        open={open}
        onOpenChange={(o) => {
          if (!cancel.isPending) setOpen(o);
          if (!o) cancel.reset();
        }}
        title="Cancel this build?"
        description={`${APP_LABEL[run.repo]}: "${run.title}" stops where it is now, and the steps it has not reached will not run. You can run it again from GitHub.`}
        confirmLabel="Cancel build"
        pendingLabel="Cancelling"
        pending={cancel.isPending}
        destructive
        error={cancel.error?.message ?? null}
        onConfirm={() => cancel.mutate({ repo: run.repo, run: run.id }, { onSuccess: () => setOpen(false) })}
      />
    </>
  );
}

/** Says plainly when a build is stuck in GitHub's queue, and starts it again in one tap. */
function StuckNotice({ run, now }: { run: Run; now: number }) {
  const restart = useRunAction("restart");
  const minutes = Math.floor((now - Date.parse(run.startedAt)) / 60_000);
  return (
    <div role="status" className="flex flex-col gap-3 border border-danger/40 bg-danger/10 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-5">
      <div className="text-sm text-foreground">
        <p>This build has waited {minutes} minutes although the Mac is online and free.</p>
        <p className="mt-0.5 text-xs text-muted-foreground">
          {restart.error ? restart.error.message : "GitHub sometimes hands a build to a connection the Mac no longer has, and then it never starts. Starting it again fixes that."}
        </p>
      </div>
      <Button size="sm" className="min-h-11 shrink-0 sm:min-h-0" disabled={restart.isPending} onClick={() => restart.mutate({ repo: run.repo, run: run.id })}>
        {restart.isPending ? "Starting again" : "Start it again"}
      </Button>
    </div>
  );
}

/** Re-runs only the failed jobs of a finished build: the passed ones are kept, like a checkpoint. */
function RetryFailed({ run }: { run: Run }) {
  const retry = useRunAction("retry");
  return (
    <span className="inline-flex flex-col items-start gap-1">
      <Button variant="outline" size="sm" className="min-h-11 sm:min-h-0" disabled={retry.isPending || retry.isSuccess} onClick={() => retry.mutate({ repo: run.repo, run: run.id })}>
        <RotateCcw aria-hidden />
        {retry.isPending ? "Starting" : retry.isSuccess ? "Running again" : "Re-run failed jobs"}
      </Button>
      {retry.error ? <span className="text-xs text-danger">{retry.error.message}</span> : null}
    </span>
  );
}

function Summary({ run, now }: { run: Run; now: number }) {
  const state = stateOf(run.status, run.conclusion);
  const cell = "flex flex-col gap-1";
  const label = "tracking-label text-[0.6rem] uppercase text-muted-foreground";
  return (
    <div className="grid grid-cols-2 gap-x-6 gap-y-4 border border-border px-4 py-4 sm:flex sm:flex-wrap sm:items-end sm:gap-x-10 sm:px-5">
      <div className={cn(cell, "col-span-2 min-w-0 sm:max-w-md")}>
        <span className={label}>{APP_LABEL[run.repo]} · {run.workflow}</span>
        <span className="truncate text-sm text-foreground">{run.title}</span>
        <span className="text-xs text-muted-foreground">
          {run.actor ? `${run.actor} · ` : ""}
          {run.sha} on {run.branch} · {ago(run.startedAt, now)}
        </span>
      </div>
      <div className={cell}>
        <span className={label}>Status</span>
        <span className="inline-flex items-center gap-2 font-display text-lg text-foreground">
          <StateIcon state={state} />
          {STATE_LABEL[state]}
        </span>
      </div>
      <div className={cell}>
        <span className={label}>Total time</span>
        <span className="font-display text-lg text-foreground tabular-nums">{shortDuration(run.startedAt, run.status === "completed" ? run.updatedAt : null, now)}</span>
      </div>
      <div className="col-span-2 flex flex-wrap items-center gap-x-4 gap-y-2 sm:ml-auto">
        {run.status !== "completed" ? <CancelRun run={run} /> : null}
        {state === "failure" ? <RetryFailed key={`${run.id}-${run.attempt ?? 1}`} run={run} /> : null}
        <a href={run.url} target="_blank" rel="noreferrer" className="inline-flex min-h-11 items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground">
          Open on GitHub <ExternalLink aria-hidden className="size-3.5" />
        </a>
      </div>
    </div>
  );
}

function RunDetail({ run, runner, jobParam, now, onJob }: { run: Run; runner: Overview["runner"] | undefined; jobParam: number | undefined; now: number; onJob: (id: number) => void }) {
  const { data, isPending, isError, error } = useRunJobs(run.repo, run.id);
  const jobs = data?.jobs ?? [];
  // The chosen job, else the one that failed, else the one at work, else the first.
  const job =
    jobs.find((j) => j.id === jobParam) ??
    jobs.find((j) => stateOf(j.status, j.conclusion) === "failure") ??
    jobs.find((j) => j.status === "in_progress") ??
    jobs[0];
  return (
    <div className="flex min-w-0 flex-col gap-4">
      {isStuck(run, runner, now) ? <StuckNotice run={run} now={now} /> : null}
      <Summary run={run} now={now} />
      <section className="border border-border px-4 py-5 sm:px-5">
        <h2 className="tracking-label mb-4 text-[0.6rem] uppercase text-muted-foreground">Jobs</h2>
        {isError ? (
          <p className="text-sm text-danger">{error.message}</p>
        ) : isPending ? (
          <div aria-hidden className="flex flex-col gap-3 sm:flex-row sm:items-center">
            {[60, 60, 60].map((_, i) => (
              <Skeleton key={i} className="h-12 sm:w-60" />
            ))}
          </div>
        ) : jobs.length === 0 ? (
          <p className="text-sm text-muted-foreground">This run has no jobs yet.</p>
        ) : (
          <RunGraph jobs={jobs} selectedId={job?.id} now={now} onSelect={(j) => onJob(j.id)} />
        )}
      </section>
      {job ? <JobLogView key={job.id} repo={run.repo} job={job} now={now} /> : null}
    </div>
  );
}

/** The local Builds page: both apps' GitHub builds, the Mac runner's state, and every job's log. */
export function BuildsView() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const app = (params.get("app") ?? "all") as Repo | "all";
  const [runRepo, runId] = (params.get("run") ?? "").split("-");
  const jobParam = Number(params.get("job")) || undefined;

  useBuildsStream();
  const builds = useBuilds();
  const runs = (builds.data?.runs ?? []).filter((r) => app === "all" || r.repo === app);
  const run = runs.find((r) => r.repo === runRepo && String(r.id) === runId) ?? runs[0];
  const now = useNow(Boolean(builds.data?.runs.some((r) => r.status !== "completed")));

  const go = (next: Record<string, string | null>) => {
    const q = new URLSearchParams(params.toString());
    for (const [k, v] of Object.entries(next)) {
      if (v === null) q.delete(k);
      else q.set(k, v);
    }
    router.replace(`${pathname}?${q.toString()}`, { scroll: false });
  };

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <PillGroup label="Which app" options={APPS} value={app} onChange={(v) => go({ app: v === "all" ? null : v, run: null, job: null })} />
        <RunnerStatus runner={builds.data?.runner} />
      </div>
      {builds.isError && !builds.data ? (
        <EmptyState icon={Hammer} title="Builds could not be loaded" text={builds.error.message} />
      ) : (
        <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-6 lg:grid-cols-[minmax(0,20rem)_minmax(0,1fr)]">
          <div className="flex min-w-0 flex-col gap-6 lg:sticky lg:top-6">
            <MacPanel />
            <section className="border border-border lg:max-h-[calc(100dvh-16rem)] lg:overflow-y-auto">
              <h2 className="tracking-label border-b border-border px-4 py-3 text-[0.6rem] uppercase text-muted-foreground">Latest builds</h2>
              {builds.isPending ? (
                <RunListSkeleton />
              ) : runs.length === 0 ? (
                <p className="px-4 py-6 text-sm text-muted-foreground">No builds yet.</p>
              ) : (
                <RunList runs={runs} selectedId={run?.id} now={builds.dataUpdatedAt} onSelect={(r) => go({ run: `${r.repo}-${r.id}`, job: null })} />
              )}
            </section>
          </div>
          {run ? <RunDetail key={`${run.repo}-${run.id}`} run={run} runner={builds.data?.runner} jobParam={jobParam} now={now} onJob={(id) => go({ job: String(id) })} /> : null}
        </div>
      )}
    </div>
  );
}
