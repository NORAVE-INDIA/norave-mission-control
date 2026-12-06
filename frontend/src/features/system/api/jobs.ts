"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet } from "@/lib/api/client";

import { systemKeys } from "./keys";

export const jobRowSchema = z.object({
  name: z.string(),
  title: z.string(),
  every: z.enum(["tick", "day", "backup"]),
  loud: z.boolean(),
  last_at: z.string().nullish(),
  last_ms: z.number(),
  last_outcome: z.enum(["", "done", "failed", "skipped"]),
  last_reason: z.string(),
  failed_day: z.number(),
  next_at: z.string().nullish(),
});
export type JobRow = z.infer<typeof jobRowSchema>;

export const jobsReportSchema = z.object({
  jobs: z.array(jobRowSchema),
  scheduled: z.boolean(),
  last_tick_at: z.string().nullish(),
  stopped_since: z.string().nullish(),
});
export type JobsReport = z.infer<typeof jobsReportSchema>;

/** The worker's jobs and their last runs (Phase 13a1). Looked at again every five minutes while System is open. */
export function useJobs() {
  return useQuery({
    queryKey: [...systemKeys.all, "jobs"] as const,
    queryFn: ({ signal }) => apiGet("/v1/system/jobs", jobsReportSchema, signal),
    refetchInterval: 5 * 60_000,
  });
}
