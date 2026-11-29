"use client";

import { ChevronRight, ExternalLink } from "lucide-react";
import { memo, useLayoutEffect, useRef, useState } from "react";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import { useJobLog } from "../api/hooks";
import type { Job, JobLog, Repo, Step } from "../api/schemas";
import { RUNNER } from "../lib/runner";
import type { LogLine, Tone } from "../lib/parse-log";
import { jobLabel, pairSteps, shortDuration, stateOf, stepLabel, type State } from "../lib/status";
import { StateIcon } from "./state-icon";

type LogStep = JobLog["steps"][number];
type Row = { key: string; title: string; state: State; duration: string; log?: LogStep };

// A long step shows its last lines first: that is where a failure is.
const SHOWN = 400;

const LINE_TONE = {
  plain: "text-foreground",
  command: "text-muted-foreground",
  error: "bg-danger/10 text-danger",
  warning: "bg-surface-strong text-foreground",
  notice: "text-foreground",
  section: "text-muted-foreground",
} as const;

const TONE: Record<Tone, string> = {
  green: "text-success",
  red: "text-danger",
  yellow: "font-medium text-foreground",
  accent: "font-medium text-foreground",
  dim: "text-muted-foreground",
  badge: "bg-foreground px-1 text-background",
};

/** A line's text with the colours the tool printed, drawn with the page's own colours. */
function LineText({ line }: { line: LogLine }) {
  if (!line.parts) return <>{line.text}</>;
  return (
    <>
      {line.parts.map((p, i) => (
        <span key={i} className={cn(p.tone && TONE[p.tone], p.bold && "font-semibold")}>
          {p.text}
        </span>
      ))}
    </>
  );
}

// How close to the bottom still counts as "following" the newest lines.
const FOLLOW_PX = 32;

/**
 * One open step's log. It opens at the last line (where a failure is) and keeps following new
 * lines as they arrive, until the reader scrolls up; scrolling back down follows again.
 */
function LogLines({ step }: { step: LogStep }) {
  const [all, setAll] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const hidden = all ? 0 : Math.max(0, step.lines.length - SHOWN);
  useLayoutEffect(() => {
    if (follow.current && box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [step.lines.length]);
  return (
    <div
      ref={box}
      onScroll={(e) => {
        const el = e.currentTarget;
        follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < FOLLOW_PX;
      }}
      className="max-h-[32rem] overflow-y-auto border-t border-border bg-surface"
    >
      {hidden > 0 ? (
        <button type="button" onClick={() => setAll(true)} className="min-h-11 w-full px-4 text-left text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
          Show the first {hidden.toLocaleString("en-IN")} lines too
        </button>
      ) : null}
      <ol className="overflow-x-auto py-2 font-mono text-xs leading-5">
        {step.lines.slice(hidden).map((l, i) => (
          <li key={hidden + i} className={cn("flex gap-4 px-4", LINE_TONE[l.kind])}>
            <span aria-hidden className="w-8 shrink-0 text-right text-muted-foreground/60 select-none tabular-nums">{hidden + i + 1}</span>
            {l.kind === "section" ? (
              <span className="tracking-label pt-1 font-sans text-[0.6rem] uppercase">{l.text}</span>
            ) : (
              <span className="whitespace-pre-wrap break-all">
                {l.kind === "command" ? "$ " : l.kind === "warning" ? "Warning: " : ""}
                <LineText line={l} />
              </span>
            )}
          </li>
        ))}
      </ol>
    </div>
  );
}

const StepRow = memo(function StepRow({ row }: { row: Row }) {
  const [open, setOpen] = useState(row.state === "failure");
  const canOpen = Boolean(row.log?.lines.length);
  return (
    <li>
      <button
        type="button"
        aria-expanded={canOpen ? open : undefined}
        disabled={!canOpen}
        onClick={() => setOpen((o) => !o)}
        className="flex min-h-11 w-full items-center gap-3 px-4 py-2.5 text-left transition-colors duration-150 enabled:hover:bg-surface disabled:cursor-default"
      >
        <ChevronRight aria-hidden className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform duration-200", open && "rotate-90", !canOpen && "opacity-0")} />
        <StateIcon state={row.state} />
        <span className="min-w-0 flex-1 truncate text-sm text-foreground">{stepLabel(row.title)}</span>
        {row.log?.errors ? <span className="shrink-0 text-xs text-danger">{row.log.errors === 1 ? "1 error" : `${row.log.errors} errors`}</span> : null}
        <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{row.duration}</span>
      </button>
      {open && row.log ? <LogLines step={row.log} /> : null}
    </li>
  );
});

/** Rows from the finished log, with each step's status and time from GitHub; while running, GitHub's live steps. */
function rowsOf(job: Job, log: JobLog | undefined, now: number): Row[] {
  const fromStep = (s: Step) => {
    const state = stateOf(s.status, s.conclusion);
    // A waiting step has not started, whatever start time GitHub already set.
    return { state, duration: state === "queued" ? "" : shortDuration(s.startedAt, s.completedAt, now) };
  };
  return pairSteps(job.steps, log?.steps ?? []).map(({ step, log: part }, i) => {
    // Clean up parts have no step of their own in GitHub's list: their errors decide.
    const own: State = part && part.errors > 0 ? "failure" : "success";
    return { key: `${i}-${step?.name ?? part?.title}`, title: step?.name ?? part?.title ?? "", log: part, ...(step ? fromStep(step) : { state: own, duration: "" }) };
  });
}

/** One job: its steps, each opening its own part of the log. */
export function JobLogView({ repo, job, now }: { repo: Repo; job: Job; now: number }) {
  const finished = job.status === "completed";
  // A job running on the team Mac is read live there; one on GitHub's servers waits for the full log.
  const live = !finished && job.runner === RUNNER ? job.name : null;
  const log = useJobLog(repo, job.id, finished, live);
  const rows = rowsOf(job, log.data, now);
  return (
    <section className="flex min-w-0 flex-col border border-border bg-background">
      <header className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b border-border px-4 py-3">
        <StateIcon state={stateOf(job.status, job.conclusion)} />
        <h2 className="font-display text-lg text-foreground">{jobLabel(job.name)}</h2>
        <span className="text-xs text-muted-foreground">
          {[job.runner === "norave-mac" ? "On the team Mac" : job.runner ? `On ${job.runner}` : null, shortDuration(job.startedAt, job.completedAt, now)].filter(Boolean).join(" · ")}
        </span>
        <a href={job.url} target="_blank" rel="noreferrer" className="ml-auto inline-flex min-h-11 items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground">
          Open on GitHub <ExternalLink aria-hidden className="size-3.5" />
        </a>
      </header>
      {!finished ? (
        <p className="border-b border-border px-4 py-2.5 text-xs text-muted-foreground">
          {live ? "Live: lines appear as the Mac prints them." : "Steps update live. This job runs on GitHub, so its log appears here when it finishes."}
        </p>
      ) : null}
      {log.isError ? <p className="border-b border-border px-4 py-2.5 text-xs text-danger">{log.error.message}</p> : null}
      {log.data?.notes.length ? (
        <ul className="divide-y divide-border border-b border-border">
          {log.data.notes.map((n, i) => (
            <li key={i} className={cn("px-4 py-2.5 text-sm", n.level === "failure" ? "bg-danger/10 text-danger" : "text-foreground")}>
              {n.message}
            </li>
          ))}
        </ul>
      ) : null}
      {finished && log.isPending ? (
        <ul aria-hidden className="divide-y divide-border">
          {Array.from({ length: 6 }, (_, i) => (
            <li key={i} className="flex items-center gap-3 px-4 py-3">
              <Skeleton className="size-4 rounded-full" />
              <Skeleton className={cn("h-3.5", skeletonWidth(i))} />
            </li>
          ))}
        </ul>
      ) : (
        <ul className="divide-y divide-border">
          {rows.map((r) => (
            <StepRow key={r.key} row={r} />
          ))}
        </ul>
      )}
    </section>
  );
}
