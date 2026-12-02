"use client";

import { animate, LayoutGroup, motion, useReducedMotion } from "motion/react";
import { memo, useEffect, useRef } from "react";

import { Skeleton } from "@/components/ui/skeleton";
import { ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { Photo } from "./photo";

export type RaceRow = {
  key: string;
  label: string;
  /** A quiet word beside the name, for example the selling state. */
  note?: string;
  image?: string | null;
  value: number;
  /** Greyed: too few visits to say anything yet. */
  thin?: boolean;
};

const two = (n: number) => String(n).padStart(2, "0");
// The longest bar leaves room for its number on the right.
const LONGEST = 0.82;

/** The number rolls from what it showed to the new one, written straight into the page (no render per frame). */
function RollingNumber({ value, format }: { value: number; format: (n: number) => string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const shown = useRef(value);
  const reduce = useReducedMotion();
  useEffect(() => {
    const from = shown.current;
    shown.current = value;
    if (!ref.current) return;
    // The same number can change its words when the ranking changes (60 visits, then 1m on page).
    if (reduce || from === value) {
      ref.current.textContent = format(value);
      return;
    }
    const a = animate(from, value, { duration: 0.7, ease, onUpdate: (n) => ref.current && (ref.current.textContent = format(n)) });
    return () => a.stop();
  }, [value, format, reduce]);
  return <span ref={ref}>{format(value)}</span>;
}

/** "▲ 2" or "▼ 1" beside the name for a moment after the ranking changes. */
function MoveMark({ rank }: { rank: number }) {
  const ref = useRef<HTMLSpanElement>(null);
  const last = useRef(rank);
  const reduce = useReducedMotion();
  useEffect(() => {
    const was = last.current;
    last.current = rank;
    const el = ref.current;
    if (!el || was === rank) return;
    el.textContent = was > rank ? `▲ ${was - rank}` : `▼ ${rank - was}`;
    const a = animate(el, { opacity: reduce ? [1, 1, 0] : [0, 1, 1, 0] }, { duration: 2.2, times: reduce ? [0, 0.8, 1] : [0, 0.1, 0.8, 1] });
    return () => a.stop();
  }, [rank, reduce]);
  return <span ref={ref} aria-hidden className="ml-1.5 shrink-0 border border-border px-1.5 text-[0.7rem] tabular-nums text-foreground opacity-0" />;
}

const Row = memo(function Row({ row, rank, max, format }: { row: RaceRow; rank: number; max: number; format: (n: number) => string }) {
  const reduce = useReducedMotion();
  const share = max > 0 ? (row.value / max) * LONGEST : 0;
  const delay = reduce ? 0 : (rank % 8) * 0.04;
  return (
    // A new ranking slides each row to its new place, so products overtake each other.
    <motion.li layout={reduce ? false : "position"} transition={{ duration: 0.7, ease }} className="flex items-center gap-3 sm:gap-4">
      <span className="w-6 shrink-0 text-right font-display text-base tabular-nums text-muted-foreground sm:text-lg">{two(rank)}</span>
      <Photo src={row.image} className="size-10 sm:size-12" />
      <div className="grid min-w-0 flex-1 gap-1.5">
        <span className={cn("flex min-w-0 items-baseline text-sm", row.thin ? "text-muted-foreground" : "text-foreground")}>
          <span className="truncate">{row.label}</span>
          {row.note ? <span className="ml-2 hidden shrink-0 text-xs text-muted-foreground sm:inline">{row.note}</span> : null}
          <MoveMark rank={rank} />
        </span>
        <div className="relative h-5">
          <motion.div
            className={cn("absolute inset-y-0 left-0 w-full origin-left", row.thin ? "bg-chart-3" : "bg-foreground")}
            initial={{ scaleX: reduce ? Math.max(share, 0.005) : 0 }}
            animate={{ scaleX: Math.max(share, 0.005) }}
            transition={{ duration: 0.7, ease, delay }}
          />
          <motion.span
            className="absolute top-1/2 -translate-y-1/2 whitespace-nowrap pl-2.5 font-display text-sm tabular-nums text-foreground"
            initial={{ left: reduce ? `${share * 100}%` : "0%" }}
            animate={{ left: `${share * 100}%` }}
            transition={{ duration: 0.7, ease, delay }}
          >
            <RollingNumber value={row.value} format={format} />
          </motion.span>
        </div>
      </div>
    </motion.li>
  );
});

type RaceProps = {
  /** Already ranked, a page at a time (at most 8 rows). */
  rows: RaceRow[] | undefined;
  /** The place of the first row in the whole ranking, from 1. */
  first?: number;
  /** The longest value of the whole list, so every page shares one scale. */
  max: number;
  format: (n: number) => string;
  label: string;
  className?: string;
};

/** A ranking as bold bars with the photo beside each: change what it ranks by and the rows overtake each other. */
export function Race({ rows, first = 1, max, format, label, className }: RaceProps) {
  if (!rows) return <RaceSkeleton className={className} />;
  return (
    <LayoutGroup>
      <ol aria-label={label} className={cn("grid gap-4", className)}>
        {rows.map((r, i) => (
          <Row key={r.key} row={r} rank={first + i} max={max} format={format} />
        ))}
      </ol>
    </LayoutGroup>
  );
}

const W = ["w-[55%]", "w-[70%]", "w-[48%]", "w-[65%]", "w-[58%]", "w-[72%]"];

/** The race's shape while it loads. */
export function RaceSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy aria-label="Loading" className={cn("grid gap-4", className)}>
      {W.map((w) => (
        <div key={w} className="flex items-center gap-3 sm:gap-4">
          <Skeleton className="h-4 w-6" />
          <Skeleton className="size-10 shrink-0 sm:size-12" />
          <div className="grid flex-1 gap-1.5">
            <Skeleton className="h-4 w-[40%]" />
            <Skeleton className={cn("h-5", w)} />
          </div>
        </div>
      ))}
    </div>
  );
}
