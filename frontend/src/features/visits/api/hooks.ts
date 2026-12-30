"use client";

import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";

import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { audienceSchema, bagsLeftSchema, daysSchema, demandSchema, funnelSchema, googleSearchSchema, heatSchema, minutesSchema, seasonResultSchema, todaySchema, liveSchema, teamLinkSchema, visitDetailSchema, visitListSchema } from "./schemas";

export const visitKeys = {
  all: ["visits"] as const,
  live: () => [...visitKeys.all, "live"] as const,
  lists: () => [...visitKeys.all, "list"] as const,
  list: (query: string) => [...visitKeys.lists(), query] as const,
  details: () => [...visitKeys.all, "detail"] as const,
  detail: (id: string) => [...visitKeys.details(), id] as const,
  funnels: () => [...visitKeys.all, "funnel"] as const,
  funnel: (from: string, to: string, side: string) => [...visitKeys.funnels(), from, to, side] as const,
  demand: (from: string, to: string) => [...visitKeys.all, "demand", from, to] as const,
  audience: (from: string, to: string, by: string) => [...visitKeys.all, "audience", from, to, by] as const,
  today: () => [...visitKeys.all, "today"] as const,
  bagsLeft: (page = 1, size = 20) => [...visitKeys.all, "bags-left", page, size] as const,
  google: (from: string, to: string) => [...visitKeys.all, "google", from, to] as const,
  minutes: () => [...visitKeys.all, "minutes"] as const,
  days: (from: string, to: string) => [...visitKeys.all, "days", from, to] as const,
  season: () => [...visitKeys.all, "season"] as const,
  heat: (from: string, to: string) => [...visitKeys.all, "heat", from, to] as const,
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

/** How far the visits of the days got: all of them, or those that opened one `side` of the store. */
export function useFunnel(from: string, to: string, enabled = true, side = "") {
  return useQuery({
    queryKey: visitKeys.funnel(from, to, side),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/funnel?${new URLSearchParams({ from, to, ...(side ? { side } : {}) })}`, funnelSchema, signal),
    enabled,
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

/** The audience split (source, campaign, city, device, side, hour or weekday) for the days. */
export function useAudience(from: string, to: string, by: string) {
  return useQuery({
    queryKey: visitKeys.audience(from, to, by),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/demand/audience?${new URLSearchParams({ from, to, by })}`, audienceSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** Who is on the store now, with today's visits, joins and top piece for the MCP dashboard tool. Asked again every 30 seconds while the page is on screen; `enabled` is false without the right to look. */
export function useToday(enabled = true) {
  return useQuery({
    queryKey: visitKeys.today(),
    queryFn: ({ signal }) => apiGet("/v1/analytics/today", todaySchema, signal),
    enabled,
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
  });
}

/** Visits per minute over the last hour, for the Live line. Asked again every 15 seconds while the page is on screen. */
export function useMinutes() {
  return useQuery({
    queryKey: visitKeys.minutes(),
    queryFn: ({ signal }) => apiGet("/v1/analytics/live/minutes", minutesSchema, signal),
    refetchInterval: 15_000,
    refetchIntervalInBackground: false,
  });
}

/** Visits, product opens and list joins for every day of the range, for the area charts. `enabled` is false without the right to look. */
export function useDays(from: string, to: string, enabled = true) {
  return useQuery({
    queryKey: visitKeys.days(from, to),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/days?${new URLSearchParams({ from, to })}`, daysSchema, signal),
    enabled,
    placeholderData: (previous) => previous,
  });
}

/** What the festive looks did (W6). `enabled` is false without the right to look. */
export function useSeasonResult(enabled = true) {
  return useQuery({
    queryKey: visitKeys.season(),
    queryFn: ({ signal }) => apiGet("/v1/analytics/season", seasonResultSchema, signal),
    enabled,
  });
}

/** Visits by day of the week and hour (IST) for the range, for the heatmap. */
export function useHeat(from: string, to: string) {
  return useQuery({
    queryKey: visitKeys.heat(from, to),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/heat?${new URLSearchParams({ from, to })}`, heatSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** What Google showed of the store on the days, from the last read of Search Console. */
export function useGoogleSearch(from: string, to: string) {
  return useQuery({
    queryKey: visitKeys.google(from, to),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/google-search?${new URLSearchParams({ from, to })}`, googleSearchSchema, signal),
    placeholderData: keepPreviousData,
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

/** One page of bags with something in them that nobody has changed for a day, newest first, with totals over all. */
export function useBagsLeft(page = 1, size = 20) {
  return useQuery({
    queryKey: visitKeys.bagsLeft(page, size),
    queryFn: ({ signal }) => apiGet(`/v1/analytics/bags-left?${new URLSearchParams({ page: String(page), size: String(size) })}`, bagsLeftSchema, signal),
    placeholderData: keepPreviousData,
  });
}
