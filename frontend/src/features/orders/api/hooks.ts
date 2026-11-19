"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiGet, apiSend } from "@/lib/api/client";

import { cancelledSchema, orderDetailSchema, orderPageSchema } from "./schemas";

export const orderKeys = {
  all: ["orders"] as const,
  lists: () => [...orderKeys.all, "list"] as const,
  list: (query: string) => [...orderKeys.lists(), query] as const,
  batch: (batchId: string, page: number, size: number) => [...orderKeys.lists(), "batch", batchId, page, size] as const,
  details: () => [...orderKeys.all, "detail"] as const,
  detail: (id: string) => [...orderKeys.details(), id] as const,
};

/** One page of orders. `query` is the address part from ordersQuery. */
export function useOrders(query: string) {
  return useQuery({
    queryKey: orderKeys.list(query),
    queryFn: ({ signal }) => apiGet(`/v1/orders?${query}`, orderPageSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** One page of the orders holding pieces of a batch. */
export function useBatchOrders(batchId: string, page: number, size: number, enabled = true) {
  return useQuery({
    queryKey: orderKeys.batch(batchId, page, size),
    queryFn: ({ signal }) => apiGet(`/v1/batches/${encodeURIComponent(batchId)}/orders?page=${page}&size=${size}`, orderPageSchema, signal),
    placeholderData: (previous) => previous,
    enabled,
  });
}

/** One order in full. */
export function useOrder(id: string | null) {
  return useQuery({
    queryKey: orderKeys.detail(id ?? ""),
    queryFn: ({ signal }) => apiGet(`/v1/orders/${encodeURIComponent(id ?? "")}`, orderDetailSchema, signal),
    enabled: id !== null,
  });
}

/** Cancels a paid order and refunds it in full. The API asks for a fresh code or password first; asking twice never refunds twice. */
export function useCancelOrder() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) => apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/cancel`, { reason }, cancelledSchema),
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}
