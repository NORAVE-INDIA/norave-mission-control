"use client";

import { motion, useReducedMotion } from "motion/react";
import { memo } from "react";

import { Skeleton } from "@/components/ui/skeleton";
import { ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

/** One step of the path, for example "Picked a size". The first step is the whole track of a row. */
export type Step = { key: string; label: string };

export type StepRow = {
  key: string;
  label: string;
  /** A quiet word beside the name, for example the selling state. */
  note?: string;
  /** One number per step, in the order of the steps. */
  values: number[];
  /** The number shown on the right, in words (for example "1m 20s"); the first step's number when not given. */
  display?: string;
  /** Greyed: too few visits to say anything yet. */
  thin?: boolean;
  /** Said instead of the bar, for example "No pieces yet". */
  empty?: string;
};

// Lightest for the first step, ink for the last, so the deepest step reads strongest in both themes.
const TONES = ["bg-chart-4", "bg-chart-3", "bg-chart-2", "bg-chart-1"];
const tone = (i: number, count: number) => TONES[TONES.length - count + i] ?? TONES[0];

const Row = memo(function Row({ row, steps, max, index }: { row: StepRow; steps: readonly Step[]; max: number; index: number }) {
  const reduce = useReducedMotion();
  const said = steps.map((s, i) => `${(row.values[i] ?? 0).toLocaleString("en-IN")} ${s.label.toLowerCase()}`).join(", ");
  return (
    <li className="grid gap-1.5">
      <div className="flex items-baseline justify-between gap-4">
        <span className={cn("min-w-0 truncate text-sm", row.thin ? "text-muted-foreground" : "text-foreground")}>
          {row.label}
          {row.note ? <span className="ml-2 text-xs text-muted-foreground">{row.note}</span> : null}
        </span>
        <span className={cn("shrink-0 text-sm tabular-nums", row.thin ? "text-muted-foreground" : "text-foreground")}>
          {row.empty ? null : (row.display ?? (row.values[0] ?? 0).toLocaleString("en-IN"))}
        </span>
      </div>
      {row.empty ? (
        <p className="text-xs text-muted-foreground">{row.empty}</p>
      ) : (
        <>
          <div className="relative h-2.5 bg-surface" aria-hidden>
            {/* Every step starts at the left, each later one drawn over the one before. */}
            {steps.map((s, i) => {
              const share = max > 0 ? Math.min(1, (row.values[i] ?? 0) / max) : 0;
              return (
                <motion.div
                  key={s.key}
                  className={cn("absolute inset-y-0 left-0 w-full origin-left", tone(i, steps.length))}
                  initial={{ scaleX: reduce ? share : 0 }}
                  animate={{ scaleX: share }}
                  transition={{ duration: 0.6, ease, delay: reduce ? 0 : index * 0.05 + i * 0.08 }}
                />
              );
            })}
          </div>
          <p className="flex flex-wrap gap-x-3 gap-y-0.5 text-xs tabular-nums text-muted-foreground" aria-hidden>
            {steps.slice(1).map((s, i) => (
              <span key={s.key}>
                {(row.values[i + 1] ?? 0).toLocaleString("en-IN")} {s.label.toLowerCase()}
              </span>
            ))}
          </p>
          <span className="sr-only">{said}</span>
        </>
      )}
    </li>
  );
});

/** The key above the bars: which shade is which step. */
export function StepLegend({ steps }: { steps: readonly Step[] }) {
  return (
    <ul aria-hidden className="flex flex-wrap gap-x-4 gap-y-1.5 text-xs text-muted-foreground">
      {steps.map((s, i) => (
        <li key={s.key} className="flex items-center gap-1.5">
          <span className={cn("size-2.5", tone(i, steps.length))} />
          {s.label}
        </li>
      ))}
    </ul>
  );
}

type StepBarsProps = {
  rows: StepRow[] | undefined;
  steps: readonly Step[];
  /** The longest first step of the whole list, so every page shares one scale. */
  max: number;
  label: string;
  empty: string;
  className?: string;
};

/**
 * A ranking where each row shows how far people got: the first step as the whole bar, each later step drawn darker
 * over it. Products and collections on the Demand board, a page of at most 8 rows at a time.
 */
export function StepBars({ rows, steps, max, label, empty, className }: StepBarsProps) {
  if (!rows) return <StepBarsSkeleton className={className} />;
  if (rows.length === 0) return <p className={cn("py-6 text-sm text-muted-foreground", className)}>{empty}</p>;
  return (
    <div className={cn("grid gap-5", className)}>
      <StepLegend steps={steps} />
      <ol aria-label={label} className="grid gap-5">
        {rows.map((r, i) => (
          <Row key={r.key} row={r} steps={steps} max={max} index={i} />
        ))}
      </ol>
    </div>
  );
}

const W = ["w-[55%]", "w-[70%]", "w-[48%]", "w-[65%]", "w-[58%]", "w-[72%]"];

/** The step bars' shape while they load. */
export function StepBarsSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy aria-label="Loading" className={cn("grid gap-5", className)}>
      <Skeleton className="h-3 w-[48%]" />
      {W.map((w) => (
        <div key={w} className="grid gap-1.5">
          <Skeleton className={cn("h-4", w)} />
          <Skeleton className="h-2.5 w-full" />
          <Skeleton className="h-3 w-[40%]" />
        </div>
      ))}
    </div>
  );
}
