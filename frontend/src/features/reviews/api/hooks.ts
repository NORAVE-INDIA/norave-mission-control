"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { newsKeys } from "@/features/news/api/hooks";
import { apiGet, apiSend } from "@/lib/api/client";

import { decidedSchema, type ReviewAction, reviewPageSchema } from "./schemas";

export const reviewKeys = {
  all: ["reviews"] as const,
  lists: () => [...reviewKeys.all, "list"] as const,
  list: (query: string) => [...reviewKeys.lists(), query] as const,
};

/** One page of a Reviews tab, with every tab's count. `query` is the address part (reviewsQuery). */
export function useReviews(query: string) {
  return useQuery({ queryKey: reviewKeys.list(query), queryFn: ({ signal }) => apiGet(`/v1/reviews?${query}`, reviewPageSchema, signal), placeholderData: (prev) => prev });
}

export type ReviewAnswer = { id: string; action: ReviewAction; reason?: string; reply?: string; seen: string };

/** The team's answer on a review, sent to the store. Every tab and the news refresh after it, done or refused. */
export function useAnswerReview() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: ReviewAnswer) => apiSend("POST", `/v1/reviews/${encodeURIComponent(id)}`, body, decidedSchema),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: reviewKeys.all });
      void qc.invalidateQueries({ queryKey: newsKeys.all });
    },
  });
}
