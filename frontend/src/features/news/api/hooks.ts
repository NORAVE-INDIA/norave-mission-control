"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiGet, apiSend } from "@/lib/api/client";

import { newsFeedSchema, okSchema, seenAllSchema, type NewsFeed } from "./schemas";

export const newsKeys = { all: ["news"] as const };

/** How often the news is asked for while Mission Control is open and visible. */
export const NEWS_EVERY_MS = 30_000;

/** The signed in person's news: every 30 seconds while visible, and at once when the window comes back. */
export function useNews() {
  return useQuery({
    queryKey: newsKeys.all,
    queryFn: ({ signal }) => apiGet("/v1/news", newsFeedSchema, signal),
    refetchInterval: NEWS_EVERY_MS,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
    staleTime: 10_000,
  });
}

/** Marks items seen for this person only; the dots go at once and the next ask confirms it. */
export function useMarkSeen() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ kind, keys }: { kind: string; keys: string[] }) => apiSend("POST", "/v1/news/seen", { kind, keys }, okSchema),
    onMutate: ({ kind, keys }) => {
      qc.setQueryData<NewsFeed>(newsKeys.all, (f) => f && { ...f, items: f.items.filter((i) => !(i.kind === kind && keys.includes(i.key))) });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: newsKeys.all }),
  });
}

/** Notes that this person looked at a tab's list, so its dots stop blinking. */
export function useMarkLooked() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (tab: string) => apiSend("POST", "/v1/news/looked", { tab }, okSchema),
    onMutate: (tab) => {
      qc.setQueryData<NewsFeed>(newsKeys.all, (f) => f && { ...f, looked: { ...f.looked, [tab]: new Date().toISOString() } });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: newsKeys.all }),
  });
}

/** Mark all seen on one tab, for this person. */
export function useSeenAll() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (tab: string) => apiSend("POST", "/v1/news/seen-all", { tab }, seenAllSchema),
    onMutate: (tab) => {
      qc.setQueryData<NewsFeed>(newsKeys.all, (f) => f && { ...f, items: f.items.filter((i) => i.tab !== tab) });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: newsKeys.all }),
  });
}

/** Development only: clears this person's own seen marks so every dot comes back, to try Blinking Dot again. */
export function useForgetNews() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", "/v1/news/forget", {}, okSchema),
    onSettled: () => qc.invalidateQueries({ queryKey: newsKeys.all }),
  });
}
