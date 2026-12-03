"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { productKeys } from "@/features/catalog/api/keys";
import { apiGet, apiSend } from "@/lib/api/client";

import { barcodePageSchema, changedSchema, givenSchema, historySchema, importResultSchema, type ChangeReason } from "./schemas";

export const barcodeKeys = {
  all: ["barcodes"] as const,
  lists: () => [...barcodeKeys.all, "list"] as const,
  list: (query: string) => [...barcodeKeys.lists(), query] as const,
  history: (variantId: string) => [...barcodeKeys.all, "history", variantId] as const,
};

/** One page of the Barcodes page. `query` is the address part: tab, q, page, size. */
export function useBarcodes(query: string, enabled = true) {
  return useQuery({
    queryKey: barcodeKeys.list(query),
    queryFn: ({ signal }) => apiGet(`/v1/barcodes?${query}`, barcodePageSchema, signal),
    placeholderData: keepPreviousData,
    enabled,
  });
}

export function useBarcodeHistory(variantId: string | null) {
  return useQuery({
    queryKey: barcodeKeys.history(variantId ?? ""),
    queryFn: ({ signal }) => apiGet(`/v1/variants/${encodeURIComponent(variantId ?? "")}/barcodes`, historySchema, signal),
    enabled: !!variantId,
  });
}

/** A barcode change reaches every product screen, so both lists refresh. */
function useRefresh() {
  const qc = useQueryClient();
  return () => Promise.all([qc.invalidateQueries({ queryKey: barcodeKeys.all }), qc.invalidateQueries({ queryKey: productKeys.all })]);
}

export function useGiveInHouseToAll() {
  const refresh = useRefresh();
  return useMutation({ mutationFn: () => apiSend("POST", "/v1/barcodes/inhouse", {}, givenSchema), onSettled: refresh });
}

export function useImportBarcodes() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (body: { lines: { sku: string; code: string }[]; save: boolean }) => apiSend("POST", "/v1/barcodes/import", body, importResultSchema),
    onSettled: (r, _e, v) => (v.save ? refresh() : undefined),
  });
}

export type ChangeBody = { reason: ChangeReason; note: string; last4: string; code: string; inhouse: boolean; retire: boolean };

export function useChangeBarcode() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ variantId, body }: { variantId: string; body: ChangeBody }) =>
      apiSend("POST", `/v1/variants/${encodeURIComponent(variantId)}/barcode/change`, body, changedSchema),
    onSettled: refresh,
  });
}
