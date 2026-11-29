"use client";

import { Fragment } from "react";
import { motion, useReducedMotion } from "motion/react";

import { cn } from "@/lib/utils";

import type { Job } from "../api/schemas";
import { columns, jobLabel, shortDuration, stateOf } from "../lib/status";
import { StateIcon } from "./state-icon";

const FLOW = { duration: 1.2, repeat: Infinity, ease: [0.77, 0, 0.175, 1] } as const;

/** The line between two columns. It fills from left to right while the next column is at work. */
function Connector({ live, done }: { live: boolean; done: boolean }) {
  const still = useReducedMotion();
  return (
    <div aria-hidden className="relative h-6 w-px shrink-0 self-center overflow-hidden bg-border sm:h-px sm:w-10">
      {live && !still ? (
        <>
          <motion.span className="absolute inset-0 origin-top bg-foreground sm:hidden" animate={{ scaleY: [0, 1] }} transition={FLOW} />
          <motion.span className="absolute inset-0 hidden origin-left bg-foreground sm:block" animate={{ scaleX: [0, 1] }} transition={FLOW} />
        </>
      ) : null}
      {done ? <span className="absolute inset-0 bg-foreground/60" /> : null}
    </div>
  );
}

type Props = { jobs: Job[]; selectedId?: number; now: number; onSelect: (job: Job) => void };

/** The run's jobs as a left to right graph, the way GitHub draws it. Each job opens its log. */
export function RunGraph({ jobs, selectedId, now, onSelect }: Props) {
  const cols = columns(jobs);
  return (
    <div className="flex flex-col items-stretch sm:flex-row sm:items-center sm:overflow-x-auto sm:pb-1">
      {cols.map((col, i) => {
        const states = col.map((j) => stateOf(j.status, j.conclusion));
        const prevDone = i > 0 && cols[i - 1]!.every((j) => j.status === "completed");
        return (
          <Fragment key={col.map((j) => j.id).join("-")}>
            {i > 0 ? <Connector live={states.includes("running")} done={prevDone && !states.includes("queued")} /> : null}
            <div className="flex min-w-0 flex-col divide-y divide-border border border-border bg-background sm:w-60 sm:shrink-0">
              {col.map((j, k) => (
                <button
                  key={j.id}
                  type="button"
                  aria-current={j.id === selectedId || undefined}
                  onClick={() => onSelect(j)}
                  className={cn(
                    "flex min-h-11 items-center gap-3 px-4 py-3 text-left transition-[background-color,transform] duration-150 active:scale-[0.98]",
                    j.id === selectedId ? "bg-surface" : "hover:bg-surface",
                  )}
                >
                  <StateIcon state={states[k]!} />
                  <span className="min-w-0 flex-1 truncate text-sm text-foreground">{jobLabel(j.name)}</span>
                  <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{states[k] === "queued" ? "" : shortDuration(j.startedAt, j.completedAt, now)}</span>
                </button>
              ))}
            </div>
          </Fragment>
        );
      })}
    </div>
  );
}
