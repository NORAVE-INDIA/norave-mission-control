"use client";

import { motion, useReducedMotion } from "motion/react";
import { memo } from "react";

import { Skeleton } from "@/components/ui/skeleton";
import { ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

/** The most rows a ranking draws, so the bars stay readable on a phone (and under the motion limit for lists). */
export const RANK_LIMIT = 8;

export type RankRow = {
  key: string;
  label: string;
  /** A quiet word under the name, for example the selling state. */
  note?: string;
  value: number;
  /** The value in words, for example "1m 20s"; the number itself when not given. */
  display?: string;
  /** Opens what the row is about, in a new tab. */
  href?: string;
  /** Greyed: too few visits to say anything yet. */
  thin?: boolean;
};

const Row = memo(function Row({ row, max, index }: { row: RankRow; max: number; index: number }) {
  const reduce = useReducedMotion();
  const share = max > 0 ? row.value / max : 0;
  return (
    <li className="grid grid-cols-1 gap-1.5">
      <div className="flex items-baseline justify-between gap-4">
        <span className={cn("min-w-0 truncate text-sm", row.thin ? "text-muted-foreground" : "text-foreground")}>
          {row.href ? (
            <a href={row.href} target="_blank" rel="noopener noreferrer" className="-my-3 block truncate py-3 underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-ring">
              {row.label}
            </a>
          ) : (
            row.label
          )}
          {row.note ? <span className="ml-2 text-xs text-muted-foreground">{row.note}</span> : null}
        </span>
        <span className={cn("shrink-0 text-sm tabular-nums", row.thin ? "text-muted-foreground" : "text-foreground")}>
          {row.display ?? row.value.toLocaleString("en-IN")}
        </span>
      </div>
      <div className="h-2 bg-surface" aria-hidden>
        <motion.div
          className={cn("h-full origin-left", row.thin ? "bg-chart-3" : "bg-foreground")}
          initial={{ scaleX: reduce ? share : 0 }}
          animate={{ scaleX: share }}
          transition={{ duration: 0.6, ease, delay: reduce ? 0 : index * 0.05 }}
        />
      </div>
    </li>
  );
});

/** A ranking as bars with the name above each one, longest first: products, collections, sizes. */
export function RankBars({ rows, label, empty, className, max: scale }: { rows: RankRow[] | undefined; label: string; empty: string; className?: string; max?: number }) {
  if (!rows) return <RankBarsSkeleton className={className} />;
  const shown = rows.slice(0, RANK_LIMIT);
  // A paged list passes its whole list's longest value, so every page shares one scale.
  const max = scale ?? shown.reduce((m, r) => Math.max(m, r.value), 0);
  if (shown.length === 0 || max === 0) return <p className={cn("py-6 text-sm text-muted-foreground", className)}>{empty}</p>;
  return (
    <ol aria-label={label} className={cn("grid grid-cols-1 gap-4", className)}>
      {shown.map((r, i) => (
        <Row key={r.key} row={r} max={max} index={i} />
      ))}
    </ol>
  );
}

const W = ["w-[55%]", "w-[70%]", "w-[48%]", "w-[65%]", "w-[58%]"];

/** The ranking's shape while it loads. */
export function RankBarsSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy aria-label="Loading" className={cn("grid gap-4", className)}>
      {W.map((w) => (
        <div key={w} className="grid gap-1.5">
          <Skeleton className={cn("h-4", w)} />
          <Skeleton className="h-2 w-full" />
        </div>
      ))}
    </div>
  );
}
