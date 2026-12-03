"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { apiGet } from "@/lib/api/client";

import { searchSchema } from "./schemas";

export const searchKeys = { all: ["search"] as const, query: (q: string) => [...searchKeys.all, q] as const };

/** Records matching q (two letters or more), keeping the last answer on screen while the next one loads. */
export function useSearch(q: string) {
  const text = q.trim();
  return useQuery({
    queryKey: searchKeys.query(text),
    queryFn: ({ signal }) => apiGet(`/v1/search?q=${encodeURIComponent(text)}`, searchSchema, signal),
    enabled: text.length >= 2,
    placeholderData: keepPreviousData,
    staleTime: 15_000,
  });
}
