"use client";

import { Gauge } from "lucide-react";

import { LiveLine } from "@/components/charts/live-line";
import { LiveLineChart } from "@/components/charts/live-line-chart";
import { LiveXAxis } from "@/components/charts/live-x-axis";
import { LiveYAxis } from "@/components/charts/live-y-axis";
import { Panel } from "@/components/shared/panel";
import { Skeleton } from "@/components/ui/skeleton";
import { formatTime } from "@/lib/format";
import { cn } from "@/lib/utils";

import type { ApiLatency } from "../api/use-api-latency";

/** 0.8 ms, 4.2 ms, 37 ms: one decimal only while it matters. */
export const ms = (v: number) => `${v < 10 ? v.toFixed(1) : Math.round(v)} ms`;
const ink = { up: "var(--chart-1)", down: "var(--chart-1)", flat: "var(--chart-1)" };

/** Live response time of the Mission Control server, measured from this browser. */
export function ApiLatencyChart({ latency, className }: { latency: ApiLatency; className?: string }) {
  const { points, latest, average, online } = latency;

  const status =
    online === null ? "Measuring" : online ? `Now ${ms(latest ?? 0)}, average ${ms(average ?? 0)}` : "Not reachable";

  return (
    <Panel
      className={className}
      title="Server response time"
      icon={Gauge}
      description="Measured every 2 seconds from this browser"
      action={
        <span
          aria-live="polite"
          className={online === false ? "text-xs text-danger" : "text-xs text-muted-foreground tabular-nums"}
        >
          {status}
        </span>
      }
    >
      <div className="h-[300px]">
        {points.length < 2 ? (
          online === false ? (
            <ServerDown className="h-full" />
          ) : (
            <LatencyChartSkeleton />
          )
        ) : (
          <div className="relative h-full">
            <div className={cn("h-full transition-opacity duration-(--duration-base)", online === false && "opacity-30")}>
              <LiveLineChart
                data={points}
                value={latest ?? points[points.length - 1].value}
                window={60}
                paused={online === false}
                margin={{ left: 52, right: 72 }}
              >
                <LiveLine dataKey="value" stroke="var(--chart-1)" momentumColors={ink} formatValue={ms} strokeWidth={1.5} />
                <LiveXAxis numTicks={4} formatTime={(t) => formatTime(new Date(t))} />
                <LiveYAxis position="left" formatValue={ms} minGap={36} />
              </LiveLineChart>
            </div>
            {online === false ? <ServerDown className="absolute inset-0" /> : null}
          </div>
        )}
      </div>
    </Panel>
  );
}

function ServerDown({ className }: { className?: string }) {
  return (
    <div role="status" className={cn("flex flex-col items-center justify-center gap-2 text-center", className)}>
      <p className="text-sm text-foreground">The server is not answering.</p>
      <p className="max-w-xs text-xs text-muted-foreground">
        Start it with npm run mission-control. The chart picks up again by itself.
      </p>
    </div>
  );
}

function LatencyChartSkeleton() {
  return (
    <div aria-hidden className="flex h-full flex-col justify-end gap-3">
      <Skeleton className="h-full w-full opacity-60" />
      <div className="flex justify-between">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-2.5 w-16" />
        ))}
      </div>
    </div>
  );
}
