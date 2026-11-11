"use client";

import { LiveLine } from "@/components/charts/live-line";
import { LiveLineChart } from "@/components/charts/live-line-chart";
import { LiveXAxis } from "@/components/charts/live-x-axis";
import { LiveYAxis } from "@/components/charts/live-y-axis";
import { Panel } from "@/components/shared/panel";
import { Skeleton } from "@/components/ui/skeleton";
import { formatTime } from "@/lib/format";

import { useApiLatency } from "../api/use-api-latency";

/** 0.8 ms, 4.2 ms, 37 ms: one decimal only while it matters. */
export const ms = (v: number) => `${v < 10 ? v.toFixed(1) : Math.round(v)} ms`;
const ink = { up: "var(--chart-1)", down: "var(--chart-1)", flat: "var(--chart-1)" };

/** Live response time of the Mission Control server, measured from this browser. */
export function ApiLatencyChart({ className }: { className?: string }) {
  const { points, latest, average, online } = useApiLatency();

  const status =
    online === null ? "Measuring" : online ? `Now ${ms(latest ?? 0)}, average ${ms(average ?? 0)}` : "Not reachable";

  return (
    <Panel
      className={className}
      title="Server response time"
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
            <div className="flex h-full flex-col items-center justify-center gap-2 text-center">
              <p className="text-sm text-foreground">The server is not answering.</p>
              <p className="max-w-xs text-xs text-muted-foreground">
                Start it with npm run mission-control. The chart picks up again by itself.
              </p>
            </div>
          ) : (
            <LatencyChartSkeleton />
          )
        ) : (
          <LiveLineChart data={points} value={latest ?? points[points.length - 1].value} window={60} margin={{ left: 52, right: 72 }}>
            <LiveLine dataKey="value" stroke="var(--chart-1)" momentumColors={ink} formatValue={ms} strokeWidth={1.5} />
            <LiveXAxis numTicks={4} formatTime={(t) => formatTime(new Date(t))} />
            <LiveYAxis position="left" formatValue={ms} />
          </LiveLineChart>
        )}
      </div>
    </Panel>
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
