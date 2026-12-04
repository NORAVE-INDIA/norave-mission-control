"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { z } from "zod";

import { apiDownload, apiGet, apiSend, noContent, saveDownload } from "@/lib/api/client";

import { productKeys, variantKeys } from "./keys";
import { refreshProduct } from "./hooks";
import {
  barcodeGivenSchema,
  barcodesGivenSchema,
  barcodesSavedSchema,
  generateResultSchema,
  movementListSchema,
  priceCreatedSchema,
  priceHistorySchema,
  stockAdjustedSchema,
  variantSchema,
} from "./schemas";

const enc = encodeURIComponent;

/** For calls that answer 200 with a body this screen does not use. The editor reloads the product instead. */
const answerNotRead = z.unknown();

export type GenerateBody = { sizes: string[]; colours: string[]; skus?: Record<string, string>; low_stock_threshold?: number };

export function useGenerateVariants(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: GenerateBody) => apiSend("POST", `/v1/products/${enc(productId)}/variants/generate`, body, generateResultSchema),
    onSuccess: () => refreshProduct(qc, productId),
  });
}

export function useUpdateVariant(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: { id: string; low_stock_threshold?: number; status?: "active" | "archived" }) => apiSend("PATCH", `/v1/variants/${enc(id)}`, body, variantSchema),
    onSuccess: () => refreshProduct(qc, productId),
  });
}

export function useOrderVariants(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (ids: string[]) => apiSend("PUT", `/v1/products/${enc(productId)}/variants/order`, { ids }, answerNotRead),
    onSettled: () => refreshProduct(qc, productId),
  });
}

// ---------- barcodes (S17a) ----------

/** Give one size its barcode: a typed or scanned code, or an in-house one Mission Control makes. */
export function useGiveBarcode(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: { id: string; code?: string; inhouse?: boolean }) => apiSend("POST", `/v1/variants/${enc(id)}/barcode`, body, barcodeGivenSchema),
    onSettled: () => refreshProduct(qc, productId),
  });
}

/** Give an in-house barcode to every size of the product that has none. */
export function useGiveInHouseBarcodes(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", `/v1/products/${enc(productId)}/barcodes/inhouse`, {}, barcodesGivenSchema),
    onSettled: () => refreshProduct(qc, productId),
  });
}

/** Scan sizes in order: every scanned size's barcode in one save, all or none. */
export function useGiveBarcodes(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (sizes: { variant_id: string; code: string }[]) => apiSend("POST", `/v1/products/${enc(productId)}/barcodes`, { sizes }, barcodesSavedSchema),
    onSettled: () => refreshProduct(qc, productId),
  });
}

export type LabelSheet = "a4" | "roll";
export type LabelShow = "full" | "code" | "bars";
export type LabelPrint = { sheet: LabelSheet; show: LabelShow; skip: number; sizes: { variant_id: string; copies: number }[] };

/** Prints barcode stickers (S17c) and hands the PDF to the browser; each size's print is written down. */
export function usePrintLabels(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: LabelPrint) => saveDownload(await apiDownload(`/v1/products/${enc(productId)}/labels`, body)),
    onSettled: () => refreshProduct(qc, productId),
  });
}

const receivedSchema = z.object({ pieces: z.number() });

/**
 * Stock in by scanning (S17): every counted size's pieces in one save. The key stays the same for one count, so a
 * retried save adds nothing twice.
 */
export function useReceiveStock() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ key, items }: { key: string; items: { variant_id: string; quantity: number }[] }) =>
      apiSend("POST", "/v1/stock/receive", { items }, receivedSchema, { headers: { "Idempotency-Key": key } }),
    onSettled: () => qc.invalidateQueries({ queryKey: productKeys.all }),
  });
}

export const stockCountSchema = z.object({
  rows: z.array(
    z.object({
      variant_id: z.string(),
      product_name: z.string(),
      size: z.string(),
      sku: z.string(),
      on_hand: z.number(),
      counted: z.number(),
      change: z.number(),
      reserved: z.number(),
      problem: z.string().nullish(),
    }),
  ),
  /** Sizes of the scanned products that hold stock but were not scanned: each can be counted as none. */
  not_scanned: z
    .array(z.object({ variant_id: z.string(), product_name: z.string(), size: z.string(), sku: z.string(), on_hand: z.number() }))
    .default([]),
  applied: z.number(),
});
export type StockCount = z.infer<typeof stockCountSchema>;

/**
 * Stock count (Phase 3): with apply false the counted sizes come back beside Mission Control's stock; with apply true
 * each size is set to its count in one save. The key stays the same for one count, so a retried save changes nothing twice.
 */
export function useCountStock() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ key, apply, items }: { key: string; apply: boolean; items: { variant_id: string; counted: number; on_hand?: number }[] }) =>
      apiSend("POST", "/v1/stock/count", { items, apply }, stockCountSchema, { headers: { "Idempotency-Key": key } }),
    onSettled: (_d, _e, v) => (v.apply ? qc.invalidateQueries({ queryKey: productKeys.all }) : undefined),
  });
}

// ---------- prices ----------

export function usePriceHistory(variantId: string | null, page: number, size: number) {
  return useQuery({
    queryKey: variantKeys.prices(variantId ?? "", page, size),
    queryFn: ({ signal }) => apiGet(`/v1/variants/${enc(variantId ?? "")}/prices?page=${page}&size=${size}`, priceHistorySchema, signal),
    enabled: variantId !== null,
    // Earlier pages of the same variant stay while the next loads. Another variant's rows never show.
    placeholderData: (previous, previousQuery) => (previousQuery?.queryKey[3] === variantId ? previous : undefined),
  });
}

export type PriceBody = {
  variant_ids: string[];
  kind: "regular" | "sale";
  price_paise: number;
  /** Regular prices only. The server fills it for a sale. */
  mrp_paise?: number;
  /** Empty means now. */
  starts_at: string | null;
  /** Sales only. */
  ends_at?: string;
  note?: string;
};

/** The key is made when the dialog opens, so pressing Save twice or retrying never writes a second price. */
export function useSetPrice(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ key, ...body }: PriceBody & { key: string }) =>
      apiSend("POST", `/v1/products/${enc(productId)}/prices`, body, priceCreatedSchema, { headers: { "Idempotency-Key": key } }),
    onSuccess: () => Promise.all([refreshProduct(qc, productId), qc.invalidateQueries({ queryKey: variantKeys.all })]),
  });
}

export function useEndSale(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (priceId: string) => apiSend("POST", `/v1/prices/${enc(priceId)}/end`, undefined, answerNotRead),
    onSuccess: () => Promise.all([refreshProduct(qc, productId), qc.invalidateQueries({ queryKey: variantKeys.all })]),
  });
}

export function useCancelPrice(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (priceId: string) => apiSend("DELETE", `/v1/prices/${enc(priceId)}`, undefined, noContent),
    onSuccess: () => Promise.all([refreshProduct(qc, productId), qc.invalidateQueries({ queryKey: variantKeys.all })]),
  });
}

// ---------- stock ----------

export function useMovements(variantId: string | null, page: number, size: number) {
  return useQuery({
    queryKey: variantKeys.movements(variantId ?? "", page, size),
    queryFn: ({ signal }) => apiGet(`/v1/variants/${enc(variantId ?? "")}/stock-movements?page=${page}&size=${size}`, movementListSchema, signal),
    enabled: variantId !== null,
    placeholderData: (previous, previousQuery) => (previousQuery?.queryKey[3] === variantId ? previous : undefined),
  });
}

export type AdjustBody = { mode: "add" | "remove" | "set"; quantity: number; reason: "restock" | "adjustment"; note?: string };

export function useAdjustStock(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, key, ...body }: AdjustBody & { id: string; key: string }) =>
      apiSend("POST", `/v1/variants/${enc(id)}/stock/adjust`, body, stockAdjustedSchema, { headers: { "Idempotency-Key": key } }),
    onSuccess: () => Promise.all([refreshProduct(qc, productId), qc.invalidateQueries({ queryKey: variantKeys.all })]),
  });
}
