"use client";

import { useApiLatency } from "../api/use-api-latency";

import { JobsCard } from "./jobs-card";
import { PublishingQueueCard } from "./publishing-queue-card";
import { ServicesCard } from "./services-card";
import { ApiLatencyChart } from "./api-latency-chart";
import { SystemReading } from "./system-reading";
import { SystemStatusCard } from "./system-status-card";

/**
 * The live check feeds both panels, so they never disagree about an outage. `full` adds the outside services and the
 * worker's jobs (13a), for the System page; the dashboard keeps the short view and System holds the rest.
 */
export function SystemOverview({ full = false }: { full?: boolean }) {
  const latency = useApiLatency();
  return (
    <div className="mt-4 grid grid-cols-1 gap-4 lg:grid-cols-3">
      <ApiLatencyChart latency={latency} className="lg:col-span-2" />
      <SystemStatusCard serverOnline={latency.online} />
      {full ? <ServicesCard className="lg:col-span-3" /> : null}
      <PublishingQueueCard className="lg:col-span-3" />
      {full ? <JobsCard className="lg:col-span-3" /> : null}
      {full ? <SystemReading className="lg:col-span-3" /> : null}
    </div>
  );
}
