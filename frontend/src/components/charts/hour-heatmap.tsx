"use client";

import { memo } from "react";

import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/**
 * A week by hour heatmap: 7 rows (Monday first) of 24 hours, each cell shaded by its count against the busiest hour.
 * Bklit has no heatmap, so this one is built on the same chart tokens. It draws no motion per cell (168 of them).
 */

const SHADE = ["bg-surface", "bg-chart-4", "bg-chart-3", "bg-chart-2", "bg-chart-1"] as const;
const DAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"] as const;
export const DAY_NAMES = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"] as const;

/** 0 to 23 as "12 AM", "7 PM". */
export function hourName(hour: number): string {
  const h = ((hour % 24) + 24) % 24;
  return `${h % 12 === 0 ? 12 : h % 12} ${h < 12 ? "AM" : "PM"}`;
}

/** How dark a cell is, 0 to 4: none, then four even steps up to the busiest hour. */
export function shadeOf(value: number, max: number): number {
  if (value <= 0 || max <= 0) return 0;
  return Math.min(4, Math.max(1, Math.ceil((value / max) * 4)));
}

const DayRow = memo(function DayRow({ day, values, max, unit }: { day: number; values: number[]; max: number; unit: string }) {
  return (
    <div role="row" className="contents">
      <span role="rowheader" className="pr-2 text-[0.65rem] leading-none text-muted-foreground">
        {DAYS[day]}
      </span>
      {values.map((v, h) => {
        const text = `${DAY_NAMES[day]} ${hourName(h)}: ${v.toLocaleString("en-IN")} ${unit}`;
        return <span key={h} role="gridcell" aria-label={text} title={text} className={cn("aspect-square min-w-0", SHADE[shadeOf(v, max)])} />;
      })}
    </div>
  );
});

type HourHeatmapProps = {
  /** 7 rows, Monday first, of 24 counts each. */
  rows: number[][] | undefined;
  /** What a count is, in the plural, for the cell labels: "visits". */
  unit: string;
  label: string;
  className?: string;
};

/** When people come, by day of the week and hour of the day. */
export function HourHeatmap({ rows, unit, label, className }: HourHeatmapProps) {
  if (!rows) return <HourHeatmapSkeleton className={className} />;
  const max = rows.reduce((m, r) => r.reduce((n, v) => Math.max(n, v), m), 0);
  return (
    <div className={cn("grid gap-3", className)}>
      <div role="grid" aria-label={label} className="grid grid-cols-[auto_repeat(24,minmax(0,1fr))] items-center gap-0.5">
        {rows.map((values, d) => (
          <DayRow key={DAYS[d]} day={d} values={values} max={max} unit={unit} />
        ))}
        <span aria-hidden />
        {Array.from({ length: 24 }, (_, h) => (
          <span key={h} aria-hidden className="pt-1 text-[0.6rem] leading-none whitespace-nowrap text-muted-foreground">
            {h % 6 === 0 ? hourName(h) : ""}
          </span>
        ))}
      </div>
      <div className="flex items-center gap-2 text-[0.65rem] text-muted-foreground" aria-hidden>
        <span>Fewer</span>
        {SHADE.map((s) => (
          <span key={s} className={cn("size-3", s)} />
        ))}
        <span>More</span>
      </div>
    </div>
  );
}

/** The heatmap's shape while it loads. */
export function HourHeatmapSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy aria-label="Loading" className={cn("grid gap-1", className)}>
      {DAYS.map((d) => (
        <Skeleton key={d} className="h-3 w-full sm:h-4" />
      ))}
    </div>
  );
}
