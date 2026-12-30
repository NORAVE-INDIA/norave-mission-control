"use client";

import { useMemo } from "react";

import { Area, AreaChart } from "@/components/charts/area-chart";
import { Grid } from "@/components/charts/grid";
import { ChartTooltip } from "@/components/charts/tooltip";
import { XAxis } from "@/components/charts/x-axis";
import { Skeleton } from "@/components/ui/skeleton";
import { useIsMobile } from "@/hooks/use-mobile";
import { cn } from "@/lib/utils";

import { dayDate, dayLabel } from "../../lib/charts";

/** The numbers a day chart can draw: the first is the soft area, the rest are lines over it. */
export type DaySeries = "visits" | "product_visits" | "joins" | "men" | "women" | "shown" | "clicks" | "ai_shown";

/** One day with the numbers its chart draws; one left out draws as zero. */
type ChartDay = { day: string } & Partial<Record<DaySeries, number | null>>;

const LOOK: Record<DaySeries, { label: string; color: string; swatch: string }> = {
  visits: { label: "Visits", color: "var(--chart-1)", swatch: "bg-chart-1" },
  product_visits: { label: "Opened a product", color: "var(--chart-2)", swatch: "bg-chart-2" },
  joins: { label: "Joined a list", color: "var(--chart-3)", swatch: "bg-chart-3" },
  men: { label: "Men's side", color: "var(--chart-1)", swatch: "bg-chart-1" },
  women: { label: "Women's side", color: "var(--chart-2)", swatch: "bg-chart-2" },
  shown: { label: "Times shown", color: "var(--chart-1)", swatch: "bg-chart-1" },
  clicks: { label: "Clicks", color: "var(--chart-2)", swatch: "bg-chart-2" },
  ai_shown: { label: "Shown in AI answers", color: "var(--chart-3)", swatch: "bg-chart-3" },
};

const KEYS = Object.keys(LOOK) as DaySeries[];

type DaysChartProps = {
  days: ChartDay[] | undefined;
  series?: readonly DaySeries[];
  /** Read aloud in place of the drawing, for example "Visits per day". */
  label: string;
  className?: string;
};

/** A number per day as a soft area (visits, times shown), with the others as lines over it. Every day is drawn, quiet ones at zero. */
export function DaysChart({ days, series = ["visits"], label, className }: DaysChartProps) {
  const mobile = useIsMobile();
  const data = useMemo(
    () => (days ?? []).map((d) => ({ date: dayDate(d.day), ...Object.fromEntries(KEYS.map((k) => [k, d[k] ?? 0])) })),
    [days],
  );
  const labels = useMemo(() => (days ?? []).map((d) => dayLabel(d.day)), [days]);

  if (!days) return <DaysChartSkeleton className={className} />;
  // A single day is a dot, not a shape, so it reads better as its numbers.
  if (days.length < 2) return <OneDay day={days[0]} series={series} className={className} />;

  const [first, ...rest] = series;
  return (
    <figure aria-label={label} className={cn("m-0 grid gap-2", className)}>
      <div className="h-56 sm:h-72">
        <AreaChart data={data} aspectRatio="auto" className="h-full" margin={{ left: 20, right: 20, top: 16, bottom: 28 }}>
          <Grid horizontal />
          <Area dataKey={first} fill={LOOK[first].color} stroke={LOOK[first].color} fillOpacity={0.18} strokeWidth={1.5} />
          {rest.map((k) => (
            <Area key={k} dataKey={k} fill={LOOK[k].color} stroke={LOOK[k].color} fillOpacity={0} strokeWidth={1.5} />
          ))}
          <XAxis numTicks={Math.min(days.length, mobile ? 4 : days.length > 14 ? 5 : 7)} labels={labels} />
          <ChartTooltip
            showDatePill={false}
            rows={(p) => series.map((k) => ({ color: LOOK[k].color, label: LOOK[k].label, value: Number(p[k] ?? 0).toLocaleString("en-IN") }))}
          />
        </AreaChart>
      </div>
      {series.length > 1 ? (
        <figcaption className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
          {series.map((k) => (
            <span key={k} className="inline-flex items-center gap-1.5">
              <span aria-hidden className={cn("h-0.5 w-3", LOOK[k].swatch)} />
              {LOOK[k].label}
            </span>
          ))}
        </figcaption>
      ) : null}
    </figure>
  );
}

function OneDay({ day, series, className }: { day: ChartDay | undefined; series: readonly DaySeries[]; className?: string }) {
  return (
    <div className={cn("flex h-56 flex-wrap content-end gap-x-8 gap-y-4 sm:h-72", className)}>
      {series.map((k) => (
        <div key={k} className="flex min-w-0 flex-col gap-1">
          <span className="font-display text-4xl leading-none text-foreground tabular-nums">{(day?.[k] ?? 0).toLocaleString("en-IN")}</span>
          <span className="text-xs text-muted-foreground">{LOOK[k].label}</span>
        </div>
      ))}
    </div>
  );
}

const BARS = ["h-[38%]", "h-[52%]", "h-[44%]", "h-[63%]", "h-[57%]", "h-[71%]", "h-[49%]", "h-[66%]", "h-[54%]", "h-[60%]", "h-[47%]", "h-[68%]"];

/** The chart's shape while it loads: a row of soft bars, never a spinner. */
export function DaysChartSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy aria-label="Loading" className={cn("flex h-56 items-end gap-2 sm:h-72", className)}>
      {BARS.map((h) => (
        <Skeleton key={h} className={cn("flex-1", h)} />
      ))}
    </div>
  );
}
