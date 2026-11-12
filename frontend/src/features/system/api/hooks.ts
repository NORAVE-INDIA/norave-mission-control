"use client";

import { useQuery } from "@tanstack/react-query";

import { apiGet } from "@/lib/api/client";

import { systemKeys } from "./keys";
import { systemStatusSchema } from "./schemas";

/**
 * Server and database status. It wakes the database, so it loads once per
 * visit and on demand, never on a timer (Neon must be able to sleep).
 */
export function useSystemStatus() {
  return useQuery({
    queryKey: systemKeys.status(),
    queryFn: ({ signal }) => apiGet("/v1/system/status", systemStatusSchema, signal),
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    retry: 1,
  });
}
