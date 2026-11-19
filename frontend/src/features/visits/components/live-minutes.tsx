"use client";

import { useMemo } from "react";
import { Clock } from "lucide-react";

import { Area, AreaChart } from "@/components/charts/area-chart";
import { Grid } from "@/components/charts/grid";
import { ChartTooltip } from "@/components/charts/tooltip";
import { XAxis } from "@/components/charts/x-axis";
import { Panel } from "@/components/shared/panel";

import { useMinutes } from "../api/hooks";
import { minuteLabel } from "../lib/charts";
import { DaysChartSkeleton } from "./charts/days-chart";

const visitsText = (n: number) => `${n.toLocaleString("en-IN")} ${n === 1 ? "visit" : "visits"}`;

/** The last hour on the store, minute by minute: how many visits did something in each one. Refreshes by itself. */
export function LiveMinutes({ className }: { className?: string }) {
  const minutes = useMinutes();
  const points = minutes.data?.minutes;
  const data = useMemo(() => (points ?? []).map((m) => ({ date: new Date(m.at), visits: m.visits })), [points]);
  const labels = useMemo(() => (points ?? []).map((m) => minuteLabel(m.at)), [points]);
  const quiet = points !== undefined && points.every((m) => m.visits === 0);

  return (
    <Panel title="Last hour" icon={Clock} description="Visits doing something on the store, minute by minute." className={className}>
      {!points ? (
        minutes.error ? (
          <p className="py-6 text-sm text-muted-foreground">The last hour could not load. It tries again by itself.</p>
        ) : (
          <DaysChartSkeleton className="h-44 sm:h-52" />
        )
      ) : quiet || points.length < 2 ? (
        <p className="py-6 text-sm text-muted-foreground">Nobody did anything on the store in the last hour.</p>
      ) : (
        <figure aria-label="Visits per minute over the last hour" className="m-0 h-44 sm:h-52">
          <AreaChart data={data} aspectRatio="auto" className="h-full" margin={{ left: 32, right: 32, top: 12, bottom: 28 }}>
            <Grid horizontal />
            <Area dataKey="visits" fill="var(--chart-1)" stroke="var(--chart-1)" fillOpacity={0.18} strokeWidth={1.5} />
            <XAxis numTicks={4} labels={labels} />
            <ChartTooltip showDatePill={false} rows={(p) => [{ color: "var(--chart-1)", label: "That minute", value: visitsText(Number(p.visits ?? 0)) }]} />
          </AreaChart>
        </figure>
      )}
    </Panel>
  );
}
