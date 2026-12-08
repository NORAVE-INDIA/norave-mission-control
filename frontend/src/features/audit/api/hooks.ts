"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { apiGet } from "@/lib/api/client";

import { dateRangeBackwards, toApiQuery, type AuditFilters } from "../lib/filters";
import { auditKeys } from "./keys";
import { auditListSchema } from "./schemas";

/** One page of the audit log. The previous page stays on screen while the next one loads. */
/** `every` asks again on a timer while the tab is in view, for a list left open (the dashboard's Team activity). */
export function useAuditLog(filters: AuditFilters, enabled: boolean, every?: number) {
  return useQuery({
    queryKey: auditKeys.list(filters),
    queryFn: ({ signal }) => apiGet(`/v1/audit?${toApiQuery(filters)}`, auditListSchema, signal),
    enabled: enabled && !dateRangeBackwards(filters),
    placeholderData: keepPreviousData,
    refetchInterval: every,
  });
}
