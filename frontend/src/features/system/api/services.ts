"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet } from "@/lib/api/client";

import { systemKeys } from "./keys";

export const serviceRowSchema = z.object({
  key: z.string(),
  name: z.string(),
  state: z.enum(["ok", "problem", "not_set_up", "unknown"]),
  what: z.string(),
  at: z.string().nullish(),
  count: z.number(),
});
export type ServiceRow = z.infer<typeof serviceRowSchema>;

export const servicesReportSchema = z.object({ services: z.array(serviceRowSchema), can_fix: z.boolean() });
export type ServicesReport = z.infer<typeof servicesReportSchema>;

/** The outside services (Phase 13a2), from facts already kept: a visit calls none of them. Again every five minutes. */
export function useServices() {
  return useQuery({
    queryKey: [...systemKeys.all, "services"] as const,
    queryFn: ({ signal }) => apiGet("/v1/system/services", servicesReportSchema, signal),
    refetchInterval: 5 * 60_000,
  });
}
