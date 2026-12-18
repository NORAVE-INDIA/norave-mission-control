"use client";

import { CircleCheck, RotateCw, Server, TriangleAlert } from "lucide-react";
import { useEffect, useRef } from "react";

import { Panel } from "@/components/shared/panel";
import { StateMark } from "@/components/shared/state-mark";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatDate, formatTime, formatUptime } from "@/lib/format";
import { cn } from "@/lib/utils";

import { useSystemStatus } from "../api/hooks";
import { useOutboxSummary } from "../api/outbox";
import type { SystemStatus } from "../api/schemas";

export const dbLabel: Record<SystemStatus["database"], { text: string; tone: "ok" | "warn" }> = {
  ok: { text: "Connected", tone: "ok" },
  unreachable: { text: "Not reachable", tone: "warn" },
  not_configured: { text: "Not set up", tone: "warn" },
};

const envLabel: Record<SystemStatus["env"], string> = {
  development: "Development",
  staging: "Staging",
  production: "Production",
};

/**
 * How Mission Control's own server is doing. Checked once per visit, and
 * again by itself when the live check sees the server come back.
 */
export function SystemStatusCard({ serverOnline }: { serverOnline: boolean | null }) {
  const { data, error, isPending, refetch, isFetching } = useSystemStatus();
  const wasDown = useRef(false);
  useEffect(() => {
    if (serverOnline === false) wasDown.current = true;
    if (serverOnline === true && wasDown.current) {
      wasDown.current = false;
      void refetch();
    }
  }, [serverOnline, refetch]);
  const down = serverOnline === false;
  const queue = useOutboxSummary().data;

  return (
    <Panel
      title="System"
      icon={Server}
      description="Mission Control server and database"
      action={
        <Button
          variant="ghost"
          size="icon"
          aria-label="Check again"
          title="Check again"
          disabled={isFetching}
          onClick={() => void refetch()}
          className="size-9"
        >
          <RotateCw className={cn("size-4", isFetching && "animate-spin motion-reduce:animate-none")} strokeWidth={1.5} />
        </Button>
      }
    >
      {isPending ? (
        <SystemStatusSkeleton />
      ) : error ? (
        <div className="flex flex-col gap-3">
          <p className="text-sm text-foreground">Could not check the system.</p>
          <p className="text-xs text-muted-foreground">{errorMessage(error)}</p>
          <Button variant="outline" className="h-11 self-start px-4" onClick={() => void refetch()}>
            Try again
          </Button>
        </div>
      ) : (
        <dl className="grid grid-cols-1 gap-x-6 gap-y-4 text-sm sm:grid-cols-2 lg:grid-cols-1 xl:grid-cols-2">
          <Row label="Server" value={down ? "Not answering" : "Running"} tone={down ? "warn" : "ok"} />
          {down ? (
            <Row label="Database" value="Unknown while the server is down" />
          ) : (
            <Row
              label="Database"
              value={dbLabel[data.database].text}
              tone={dbLabel[data.database].tone}
              detail={data.database === "ok" ? `${data.database_ms} ms` : undefined}
            />
          )}
          {queue?.needs_attention ? <Row label="Publishing" value="Needs attention" tone="warn" /> : null}
          <Row label="Environment" value={envLabel[data.env]} />
          <Row label="Up for" value={formatUptime(data.uptime_s)} />
          <Row
            label="Started"
            value={`${formatDate(new Date(data.started_at))}, ${formatTime(new Date(data.started_at))}`}
          />
          <Row label="Version" value={`${data.version} · ${data.go_version}`} />
        </dl>
      )}
    </Panel>
  );
}

function Row({ label, value, tone, detail }: { label: string; value: string; tone?: "ok" | "warn"; detail?: string }) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <dt className="tracking-label text-[0.62rem] uppercase text-muted-foreground">{label}</dt>
      <dd className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-foreground">
        {tone ? (
          <StateMark icon={tone === "ok" ? CircleCheck : TriangleAlert} tone={tone === "ok" ? "good" : "bad"} className="text-sm">
            {value}
          </StateMark>
        ) : (
          <span className="break-words">{value}</span>
        )}
        {detail ? <span className="text-xs text-muted-foreground tabular-nums">{detail}</span> : null}
      </dd>
    </div>
  );
}

function SystemStatusSkeleton() {
  return (
    <div aria-hidden className="grid grid-cols-1 gap-x-6 gap-y-4 sm:grid-cols-2 lg:grid-cols-1 xl:grid-cols-2">
      {[0, 1, 2, 3, 4, 5].map((i) => (
        <div key={i} className="flex flex-col gap-2">
          <Skeleton className="h-2.5 w-16" />
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
        </div>
      ))}
    </div>
  );
}
