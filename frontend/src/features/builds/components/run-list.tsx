"use client";

import { memo } from "react";

import { Badge } from "@/components/ui/badge";
import { skeletonWidth, Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import type { Run } from "../api/schemas";
import { ago, stateOf } from "../lib/status";
import { StateIcon } from "./state-icon";

export const APP_LABEL = { mc: "Mission Control", store: "Store" } as const;

/** The branch a run builds from, as a chip: snug for "main", capped with an ellipsis for a long name (the whole name
 * on hover and for screen readers). */
export function BranchChip({ branch }: { branch: string }) {
  return (
    <Badge variant="outline" title={branch} className="max-w-28 justify-start font-normal text-muted-foreground sm:max-w-40">
      <span className="sr-only">Branch </span>
      <span className="truncate">{branch}</span>
    </Badge>
  );
}

type RowProps = { run: Run; selected: boolean; now: number; onSelect: (run: Run) => void };

const RunRow = memo(function RunRow({ run, selected, now, onSelect }: RowProps) {
  return (
    <li>
      <button
        type="button"
        aria-current={selected || undefined}
        onClick={() => onSelect(run)}
        className={cn(
          "flex min-h-11 w-full items-start gap-3 border-l-2 px-4 py-3 text-left transition-colors duration-150 active:bg-surface",
          selected ? "border-foreground bg-surface" : "border-transparent hover:bg-surface",
        )}
      >
        <StateIcon state={stateOf(run.status, run.conclusion)} className="mt-0.5" />
        <span className="min-w-0 flex-1">
          <span className="line-clamp-2 text-sm text-foreground">{run.title}</span>
          <span className="mt-0.5 block truncate text-xs text-muted-foreground">
            {APP_LABEL[run.repo]} · {run.workflow}
          </span>
        </span>
        <span className="flex shrink-0 flex-col items-end gap-1.5 pt-0.5">
          <span className="text-xs text-muted-foreground tabular-nums">{ago(run.startedAt, now)}</span>
          {run.branch ? <BranchChip branch={run.branch} /> : null}
        </span>
      </button>
    </li>
  );
});

/** The latest runs of both apps, newest first. */
export function RunList({ runs, selectedId, now, onSelect }: { runs: Run[]; selectedId?: number; now: number; onSelect: (run: Run) => void }) {
  return (
    <ul className="divide-y divide-border">
      {runs.map((r) => (
        <RunRow key={`${r.repo}-${r.id}`} run={r} selected={r.id === selectedId} now={now} onSelect={onSelect} />
      ))}
    </ul>
  );
}

export function RunListSkeleton() {
  return (
    <ul className="divide-y divide-border" aria-hidden>
      {Array.from({ length: 6 }, (_, i) => (
        <li key={i} className="flex items-start gap-3 px-4 py-3">
          <Skeleton className="size-4 rounded-full" />
          <div className="flex flex-1 flex-col gap-1.5">
            <Skeleton className={cn("h-3.5", skeletonWidth(i))} />
            <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
          </div>
        </li>
      ))}
    </ul>
  );
}
