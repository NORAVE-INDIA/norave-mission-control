"use client";

import { useApiLatency } from "../api/use-api-latency";

import { JobsCard } from "./jobs-card";
import { PublishingQueueCard } from "./publishing-queue-card";
import { ServicesCard } from "./services-card";
import { ApiLatencyChart } from "./api-latency-chart";
import { SystemStatusCard } from "./system-status-card";

/** The live check feeds both panels, so they never disagree about an outage. */
export function SystemOverview() {
  const latency = useApiLatency();
  return (
    <div className="mt-4 grid grid-cols-1 gap-4 lg:grid-cols-3">
      <ApiLatencyChart latency={latency} className="lg:col-span-2" />
      <SystemStatusCard serverOnline={latency.online} />
      <ServicesCard className="lg:col-span-3" />
      <PublishingQueueCard className="lg:col-span-3" />
      <JobsCard className="lg:col-span-3" />
    </div>
  );
}
