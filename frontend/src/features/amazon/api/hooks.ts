"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { ApiError, apiGet, apiSend } from "@/lib/api/client";

import { amazonKeys } from "./keys";
import { checkListSchema, checkSchema, productListSchema, productViewSchema, summarySchema } from "./schemas";

export function useAmazonSummary() {
  return useQuery({ queryKey: amazonKeys.summary(), queryFn: ({ signal }) => apiGet("/v1/amazon/summary", summarySchema, signal) });
}

export function useAmazonProducts(state: string, page: number, size: number) {
  const q = new URLSearchParams({ page: String(page), size: String(size) });
  if (state) q.set("state", state);
  return useQuery({
    queryKey: amazonKeys.list(state, page, size),
    queryFn: ({ signal }) => apiGet(`/v1/amazon/products?${q}`, productListSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** One product in a check (the latest when check is ""). A product with no check yet answers 404. */
export function useAmazonProduct(id: string, check: string) {
  const q = check ? `?check=${encodeURIComponent(check)}` : "";
  return useQuery({
    queryKey: amazonKeys.detail(id, check),
    queryFn: ({ signal }) => apiGet(`/v1/amazon/products/${encodeURIComponent(id)}${q}`, productViewSchema, signal),
    retry: (count, e) => !(e instanceof ApiError && e.status === 404) && count < 1,
    placeholderData: (previous) => previous,
    enabled: id !== "",
  });
}

export function useAmazonChecks(page: number, size: number) {
  return useQuery({
    queryKey: amazonKeys.checks(page, size),
    queryFn: ({ signal }) => apiGet(`/v1/amazon/checks?page=${page}&size=${size}`, checkListSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** Upload a Seller Central listings report and compare it with the store. */
export function useUploadReport() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (file: File) => {
      const form = new FormData();
      form.append("file", file, file.name);
      return apiSend("POST", "/v1/amazon/checks/report", form, checkSchema, { timeoutMs: 60_000 });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: amazonKeys.all }),
  });
}

/** Read Amazon through the API now and compare. */
export function useCheckNow() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", "/v1/amazon/checks/run", undefined, checkSchema, { timeoutMs: 60_000 }),
    onSettled: () => qc.invalidateQueries({ queryKey: amazonKeys.all }),
  });
}

/** Set the Amazon SKU of a size, "" to use ours. */
export function useSetAmazonSku() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ variantId, sku }: { variantId: string; sku: string }) =>
      apiSend("PUT", `/v1/amazon/sizes/${encodeURIComponent(variantId)}/sku`, { amazon_sku: sku }, z.object({ saved: z.boolean() })),
    onSettled: () => qc.invalidateQueries({ queryKey: amazonKeys.all }),
  });
}
