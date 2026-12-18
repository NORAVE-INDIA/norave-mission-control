"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiGet, apiSend } from "@/lib/api/client";

import { type BatchAction, type BatchInput, type BatchShow, batchDetailSchema, batchListSchema, batchRefundsSchema } from "./schemas";

export const batchKeys = {
  all: ["batches"] as const,
  lists: () => [...batchKeys.all, "list"] as const,
  list: (productId: string, page = 1, size = 20, show: BatchShow = "") => [...batchKeys.lists(), productId, page, size, show] as const,
  details: () => [...batchKeys.all, "detail"] as const,
  detail: (id: string) => [...batchKeys.details(), id] as const,
};

/**
 * One page of batches, or of one product's ("" for all), the moving ones first, with totals over every moving batch.
 * show narrows the page to the batches one of those totals counts.
 */
export function useBatches(productId = "", page = 1, size = 20, show: BatchShow = "") {
  const q = new URLSearchParams({ page: String(page), size: String(size) });
  if (productId) q.set("product", productId);
  if (show) q.set("show", show);
  return useQuery({
    queryKey: batchKeys.list(productId, page, size, show),
    queryFn: ({ signal }) => apiGet(`/v1/batches?${q}`, batchListSchema, signal),
    placeholderData: keepPreviousData,
  });
}

/** One batch with its sizes, numbers and its product's Notify me list. */
export function useBatch(id: string) {
  return useQuery({
    queryKey: batchKeys.detail(id),
    queryFn: ({ signal }) => apiGet(`/v1/batches/${encodeURIComponent(id)}`, batchDetailSchema, signal),
  });
}

/** Plans the next batch of a product. */
export function useCreateBatch(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: BatchInput) => apiSend("POST", `/v1/products/${encodeURIComponent(productId)}/batches`, input, batchDetailSchema),
    onSuccess: (b) => {
      qc.setQueryData(batchKeys.detail(b.id), b);
      void qc.invalidateQueries({ queryKey: batchKeys.lists() });
    },
  });
}

/** The route of each action that is not an edit. */
const ACTION_PATH: Record<Exclude<BatchAction, "edit">, string> = {
  open: "open",
  close: "close",
  go_ahead: "go-ahead",
  extend: "extend",
  call_off: "call-off",
  arrive: "arrive",
  dispatch: "dispatch",
};

export type BatchActionInput =
  | { action: "edit"; body: BatchInput }
  | { action: "open" | "close" | "dispatch"; body?: undefined }
  | { action: "go_ahead"; body: { maker_name: string; cost_paise: number | null; bis_ok?: boolean } }
  | { action: "extend"; body: { dispatch_by: string } }
  | { action: "call_off"; body: { reason: string } }
  | { action: "arrive"; body: { sizes: { variant_id: string; good: number }[] } };

/**
 * Runs an action on a batch with the version on screen. Opening, extending, calling off and receiving ask for a
 * fresh code or password first (the dialog opens by itself). The product and the lists follow, so they are read again.
 */
export function useBatchAction(id: string, version: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: BatchActionInput) =>
      input.action === "edit"
        ? apiSend("PATCH", `/v1/batches/${encodeURIComponent(id)}`, { version, ...input.body }, batchDetailSchema)
        : apiSend("POST", `/v1/batches/${encodeURIComponent(id)}/${ACTION_PATH[input.action]}`, { version, ...input.body }, batchDetailSchema),
    onSuccess: (b) => {
      qc.setQueryData(batchKeys.detail(b.id), b);
      void qc.invalidateQueries({ queryKey: batchKeys.lists() });
      void qc.invalidateQueries({ queryKey: ["catalog"] });
      void qc.invalidateQueries({ queryKey: ["people"] });
    },
  });
}

/** One round of cancelling and refunding the paid orders holding pieces of a batch being called off. Asks for a fresh
 * code or password first; asking again never refunds an order twice. */
export function refundBatchOrders(id: string, reason: string) {
  return apiSend("POST", `/v1/batches/${encodeURIComponent(id)}/refund-orders`, { reason }, batchRefundsSchema, { timeoutMs: 60_000 });
}

/** The batch as it is now, outside the cache, for a step that needs its latest version. */
export function readBatch(id: string) {
  return apiGet(`/v1/batches/${encodeURIComponent(id)}`, batchDetailSchema);
}

/** One batch action with a given version, outside a hook, for the call off steps that run one after another. */
export function batchStep(id: string, action: "close" | "call_off", version: number, body: Record<string, string> = {}) {
  return apiSend("POST", `/v1/batches/${encodeURIComponent(id)}/${ACTION_PATH[action]}`, { version, ...body }, batchDetailSchema);
}
