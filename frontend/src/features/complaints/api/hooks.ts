"use client";

import { useRef } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiGet, apiSend } from "@/lib/api/client";

import { doneSchema, ticketCountsSchema, ticketDetailSchema, ticketPageSchema } from "./schemas";

export const ticketKeys = {
  all: ["complaints"] as const,
  lists: () => [...ticketKeys.all, "list"] as const,
  list: (query: string) => [...ticketKeys.lists(), query] as const,
  detail: (id: string) => [...ticketKeys.all, "detail", id] as const,
  counts: () => [...ticketKeys.all, "counts"] as const,
};

/** One page of Complaints. `query` is the address part: state, page, size. */
export function useTickets(query: string) {
  return useQuery({ queryKey: ticketKeys.list(query), queryFn: ({ signal }) => apiGet(`/v1/complaints?${query}`, ticketPageSchema, signal), placeholderData: (prev) => prev });
}

/** Open, past three and four weeks, and closed: the tabs and the dashboard tile. */
export function useTicketCounts(enabled = true) {
  return useQuery({ queryKey: ticketKeys.counts(), queryFn: ({ signal }) => apiGet("/v1/complaints/counts", ticketCountsSchema, signal), enabled });
}

export function useTicket(id: string | null) {
  return useQuery({ queryKey: ticketKeys.detail(id ?? ""), queryFn: ({ signal }) => apiGet(`/v1/complaints/${encodeURIComponent(id ?? "")}`, ticketDetailSchema, signal), enabled: !!id });
}

/** Reply, note or close on a ticket. Every list, count and the ticket refresh after it. */
export function useTicketAction(action: "reply" | "note" | "close") {
  const qc = useQueryClient();
  // The button greys out a moment after the tap, so a double tap would email the shopper twice without this.
  const sending = useRef(false);
  const m = useMutation({
    mutationFn: ({ id, text }: { id: string; text: string }) => apiSend("POST", `/v1/complaints/${encodeURIComponent(id)}/${action}`, { text }, doneSchema),
    onSettled: () => {
      sending.current = false;
      return qc.invalidateQueries({ queryKey: ticketKeys.all });
    },
  });
  const mutate: typeof m.mutate = (what, then) => {
    if (sending.current) return;
    sending.current = true;
    m.mutate(what, then);
  };
  return { ...m, mutate };
}
