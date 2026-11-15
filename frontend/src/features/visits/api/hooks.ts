"use client";

import { useMutation, useQuery } from "@tanstack/react-query";

import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { audienceSchema, demandSchema, funnelSchema, todaySchema, liveSchema, teamLinkSchema, visitDetailSchema, visitListSchema } from "./schemas";

export const visitKeys = {
  all: ["visits"] as const,
  live: () => [...visitKeys.all, "live"] as const,
  lists: () => [...visitKeys.all, "list"] as const,
  list: (query: string) => [...visitKeys.lists(), query] as const,
  details: () => [...visitKeys.all, "detail"] as const,
  detail: (id: string) => [...visitKeys.details(), id] as const,
  funnels: () => [...visitKeys.all, "funnel"] as const,
  funnel: (from: string, to: string) => [...visitKeys.funnels(), from, to] as const,
  demand: (from: string, to: string) => [...visitKeys.all, "demand", from, to] as const,
  audience: (from: string, to: string, by: string) => [...visitKeys.all, "audience", from, to, by] as const,
  today: () => [...visitKeys.all, "today"] as const,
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

/** The Demand board: totals, collections, products and options for the days. */
export function useDemand(from: string, to: string) {
  return useQuery({
    queryKey: visitKeys.demand(from, to),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/demand?${new URLSearchParams({ from, to })}`, demandSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** The audience split (source, campaign, city, device, hour or weekday) for the days. */
export function useAudience(from: string, to: string, by: string) {
  return useQuery({
    queryKey: visitKeys.audience(from, to, by),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/demand/audience?${new URLSearchParams({ from, to, by })}`, audienceSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** The four dashboard cards. Asked again every 30 seconds while the page is on screen; `enabled` is false without the right to look. */
export function useToday(enabled = true) {
  return useQuery({
    queryKey: visitKeys.today(),
    queryFn: ({ signal }) => apiGet("/v1/analytics/today", todaySchema, signal),
    enabled,
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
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
