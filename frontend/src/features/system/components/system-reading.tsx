"use client";

import { AiReading } from "@/components/shared/ai-reading";
import { cn } from "@/lib/utils";

import { useSystemStatus } from "../api/hooks";
import { useJobs } from "../api/jobs";
import { useOutboxSummary } from "../api/outbox";
import { useServices } from "../api/services";
import { systemFacts } from "../lib/system-facts";

/** Read it for me on System (E8g): every check on the page in two or three plain sentences, and what to do. */
export function SystemReading({ className }: { className?: string }) {
  const status = useSystemStatus();
  const services = useServices();
  const jobs = useJobs();
  const outbox = useOutboxSummary();
  const facts = systemFacts(
    { data: status.data, failed: status.isError },
    { data: services.data, failed: services.isError },
    { data: jobs.data, failed: jobs.isError },
    { data: outbox.data, failed: outbox.isError },
  );
  return (
    <div className={cn("border border-border p-4 sm:p-5", className)}>
      <AiReading field="system.read" facts={facts} from="the checks on this page" intro="AI can say how everything is doing and what to look at first, from these checks only." />
    </div>
  );
}
