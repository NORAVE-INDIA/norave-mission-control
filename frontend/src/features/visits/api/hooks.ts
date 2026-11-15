"use client";

import { useMutation, useQuery } from "@tanstack/react-query";

import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { funnelSchema, liveSchema, teamLinkSchema, visitDetailSchema, visitListSchema } from "./schemas";

export const visitKeys = {
  all: ["visits"] as const,
  live: () => [...visitKeys.all, "live"] as const,
  lists: () => [...visitKeys.all, "list"] as const,
  list: (query: string) => [...visitKeys.lists(), query] as const,
  details: () => [...visitKeys.all, "detail"] as const,
  detail: (id: string) => [...visitKeys.details(), id] as const,
  funnels: () => [...visitKeys.all, "funnel"] as const,
  funnel: (from: string, to: string) => [...visitKeys.funnels(), from, to] as const,
};

/** Who is on the store now. Asked again every 5 seconds, and only while the page is on screen. */
export function useLive() {
  return useQuery({
    queryKey: visitKeys.live(),
    queryFn: ({ signal }) => apiGet("/v1/analytics/live", liveSchema, signal),
    refetchInterval: 5000,
    refetchIntervalInBackground: false,
  });
}

/** One page of visits. `query` is the address part from visitsQuery. */
export function useVisits(query: string) {
  return useQuery({
    queryKey: visitKeys.list(query),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/visits?${query}`, visitListSchema, signal),
    placeholderData: (previous) => previous,
  });
}

export function useVisit(id: string | null) {
  return useQuery({
    queryKey: visitKeys.detail(id ?? ""),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/visits/${encodeURIComponent(id ?? "")}`, visitDetailSchema, signal),
    enabled: id !== null,
  });
}

export function useFunnel(from: string, to: string) {
  return useQuery({
    queryKey: visitKeys.funnel(from, to),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/funnel?${new URLSearchParams({ from, to })}`, funnelSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** Makes the "do not count this device" link. */
export function useMakeTeamLink() {
  return useMutation({ mutationFn: (label: string) => apiSend("POST", "/v1/analytics/team-link", { label }, teamLinkSchema) });
}

/** Changes the key behind the links. Asks for a fresh code first (the step up dialog opens by itself). */
export function useRotateTeamKey() {
  return useMutation({ mutationFn: () => apiSend("POST", "/v1/analytics/team-key/rotate", undefined, noContent) });
}
