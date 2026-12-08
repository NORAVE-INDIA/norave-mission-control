"use client";

import { ChevronDown } from "lucide-react";
import Link from "next/link";
import { useId, useState } from "react";

import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import { useSystemStatus } from "../api/hooks";
import { type JobsReport, useJobs } from "../api/jobs";
import { useOutboxSummary } from "../api/outbox";
import type { SystemStatus } from "../api/schemas";
import { type ServicesReport, useServices } from "../api/services";

import { SystemOverview } from "./system-overview";

type Parts = {
  status?: SystemStatus;
  statusFailed: boolean;
  services?: ServicesReport;
  servicesFailed?: boolean;
  jobs?: JobsReport;
  jobsFailed?: boolean;
  outbox?: { dead: number; needs_attention: boolean };
  outboxFailed?: boolean;
};

/**
 * What needs a look, by name, from the server, the database, outside services, the worker's jobs and store updates. A
 * check that could not be read needs a look too: a missing answer is never "All fine".
 */
export function needsLook({ status, statusFailed, services, servicesFailed, jobs, jobsFailed, outbox, outboxFailed }: Parts): string[] {
  const out: string[] = [];
  if (statusFailed) out.push("The server");
  else if (status?.database === "unreachable") out.push("The database");
  if (servicesFailed) out.push("Outside services");
  for (const s of services?.services ?? []) if (s.state === "problem") out.push(s.name);
  if (jobsFailed || jobs?.stopped_since) out.push("Scheduled jobs");
  for (const j of jobs?.jobs ?? []) if (j.last_outcome === "failed") out.push(j.title);
  if (outboxFailed || (outbox && (outbox.needs_attention || outbox.dead > 0))) out.push("Store updates");
  return out;
}

/**
 * System as one line (D5): "All fine", or what needs a look by name. It opens to the short system view the dashboard
 * used to show in full, so the latency check runs only while it is open.
 */
export function SystemLine() {
  const [open, setOpen] = useState(false);
  const panel = useId();
  // The other checks are asked again every five minutes, so the database is too; the page keeps Neon awake anyway.
  const status = useSystemStatus(5 * 60_000);
  const services = useServices();
  const jobs = useJobs();
  const outbox = useOutboxSummary();
  const loading = status.isPending || services.isPending || jobs.isPending || outbox.isPending;
  const look = needsLook({
    status: status.data,
    statusFailed: !!status.error,
    services: services.data,
    servicesFailed: !!services.error,
    jobs: jobs.data,
    jobsFailed: !!jobs.error,
    outbox: outbox.data,
    outboxFailed: !!outbox.error,
  });
  const fine = look.length === 0;
  return (
    <section id="system" aria-labelledby="system-title" className="scroll-mt-20 border border-border">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 p-4 sm:px-5">
        <h3 id="system-title" className="text-[0.65rem] tracking-label text-muted-foreground uppercase">
          System
        </h3>
        {loading ? (
          <Skeleton className="order-last h-4 w-40 sm:order-none" />
        ) : (
          <p role="status" className={cn("order-last flex min-w-0 basis-full items-center gap-2 text-sm sm:order-none sm:basis-0 sm:flex-1", fine ? "text-foreground" : "text-danger")}>
            <span aria-hidden className={cn("size-1.5 shrink-0 rounded-full", fine ? "bg-success" : "bg-danger")} />
            {fine ? "All fine" : `${look.length === 1 ? "1 needs" : `${look.length} need`} a look: ${look.join(", ")}`}
          </p>
        )}
        <span className="ml-auto flex items-center gap-4">
          <Link href="/system" className="text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
            Open System
          </Link>
          <button
            type="button"
            aria-expanded={open}
            aria-controls={panel}
            onClick={() => setOpen((v) => !v)}
            className="-mr-1 inline-flex min-h-11 items-center gap-1 px-1 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-9"
          >
            {open ? "Hide details" : "Show details"}
            <ChevronDown aria-hidden className={cn("size-3.5 transition-transform motion-reduce:transition-none", open && "rotate-180")} strokeWidth={1.5} />
          </button>
        </span>
      </div>
      <div id={panel} hidden={!open} className="border-t border-border px-4 pb-4 sm:px-5 sm:pb-5">
        {open ? <SystemOverview /> : null}
      </div>
    </section>
  );
}
