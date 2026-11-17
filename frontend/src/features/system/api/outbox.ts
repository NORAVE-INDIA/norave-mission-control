"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

export const outboxKeys = {
  all: ["outbox"] as const,
  summary: () => [...outboxKeys.all, "summary"] as const,
  dead: (page: number, size: number) => [...outboxKeys.all, "dead", page, size] as const,
};

export const outboxSummarySchema = z.object({ pending: z.number(), dead: z.number(), needs_attention: z.boolean().default(false), oldest_pending_at: z.string().nullish() });

export const outboxItemSchema = z.object({
  id: z.string(),
  event: z.string(),
  about: z.string(),
  attempts: z.number(),
  last_status: z.number().nullish(),
  last_error: z.string().nullish(),
  created_at: z.string(),
  next_attempt_at: z.string().nullish(),
});
export type OutboxItem = z.infer<typeof outboxItemSchema>;
export const outboxListSchema = z.object({ items: z.array(outboxItemSchema), total: z.number() });

/** Counts for everybody who can see content. Looked at again every minute while the page is open. */
export function useOutboxSummary() {
  return useQuery({
    queryKey: outboxKeys.summary(),
    queryFn: ({ signal }) => apiGet("/v1/outbox/summary", outboxSummarySchema, signal),
    refetchInterval: 60_000,
  });
}

/** The calls that gave up, for people who may retry them. */
export function useDeadOutbox(page: number, size: number, enabled: boolean) {
  return useQuery({
    queryKey: outboxKeys.dead(page, size),
    queryFn: ({ signal }) => apiGet(`/v1/outbox?status=dead&page=${page}&size=${size}`, outboxListSchema, signal),
    enabled,
    placeholderData: (previous) => previous,
  });
}

const answerNotRead = z.unknown();

/** Retry one dead call, or all of them when `id` is null. */
export function useRetryOutbox() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string | null) => apiSend("POST", id ? `/v1/outbox/${encodeURIComponent(id)}/retry` : "/v1/outbox/retry-all", undefined, answerNotRead),
    onSettled: () => qc.invalidateQueries({ queryKey: outboxKeys.all }),
  });
}
