import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet } from "@/lib/api/client";

/** What the store read from one search, as its chips show it, with the wishes it let go ("dropped"). */
export const understoodSchema = z.object({
  words: z.array(z.string()).nullish(),
  collections: z.array(z.object({ slug: z.string(), name: z.string() })).nullish(),
  colours: z.array(z.string()).nullish(),
  sizes: z.array(z.string()).nullish(),
  min_price_paise: z.number().nullish(),
  max_price_paise: z.number().nullish(),
  offers: z.boolean().nullish(),
  ready: z.boolean().nullish(),
  occasion: z.string().nullish(),
  sort: z.string().nullish(),
  dropped: z.array(z.string()).nullish(),
});
export type Understood = z.infer<typeof understoodSchema>;

export const searchReadingSchema = z.object({
  id: z.number(),
  at: z.string(),
  words: z.string(),
  by: z.string(),
  groq_called: z.boolean(),
  fell_back: z.string(),
  model: z.string(),
  ms: z.number(),
  results: z.number(),
  understood: understoodSchema.catch({}),
  closed: z.array(z.string()).nullish(),
});
export type SearchReading = z.infer<typeof searchReadingSchema>;

export const searchLogSchema = z.object({
  totals: z.object({
    searches: z.number(),
    by_ai: z.number(),
    groq_calls: z.number(),
    nothing_found: z.number(),
    let_go: z.number(),
    closed: z.number(),
    no_key: z.number(),
    resting: z.number(),
    minute_full: z.number(),
    failed: z.number(),
    empty: z.number(),
    avg_ms: z.number(),
  }),
  items: z.array(searchReadingSchema),
});
export type SearchLogData = z.infer<typeof searchLogSchema>;

/** The Shop search log for a range of IST days: the totals, then the newest 50 searches the filter keeps. */
export function useSearchLog(from: string, to: string, show: string) {
  return useQuery({
    queryKey: ["ai-bots", "search-log", from, to, show],
    queryFn: ({ signal }) => apiGet(`/v1/analytics/searches?${new URLSearchParams({ from, to, show })}`, searchLogSchema, signal),
    placeholderData: keepPreviousData,
  });
}
