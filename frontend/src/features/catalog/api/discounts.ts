import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import type { DownloadFormat } from "@/components/shared/download-menu";
import { apiDownload, apiGet, apiSend, saveDownload } from "@/lib/api/client";

/** Redeem codes (Phase 7, step 7a): live when saved, switched off at once, never deleted. Value is whole percent or rupees. */
export const codeTargetSchema = z.object({
  product_id: z.string(),
  variant_id: z.string().default(""),
  product_name: z.string().default(""),
  variant_label: z.string().default(""),
  // A code with its own saving on each product (owner, 9 Dec 2026): this product's percent, or rupees off each piece.
  kind: z.enum(["percent", "flat"]).optional(),
  value: z.number().optional(),
});
export type CodeTarget = z.infer<typeof codeTargetSchema>;

/** A shopper a code is kept for, or one to choose (owner, 9 Dec 2026). gone: forgotten from People since. */
export const codePersonSchema = z.object({
  id: z.string(),
  name: z.string(),
  email: z.string(),
  phone: z.string().default(""),
  place: z.string().default(""),
  gone: z.boolean().default(false),
  // Set for a role that may not see People: kept for one shopper, never who.
  hidden: z.boolean().default(false),
});
export type CodePerson = z.infer<typeof codePersonSchema>;

export const discountCodeSchema = z.object({
  id: z.string(),
  code: z.string(),
  kind: z.enum(["percent", "flat"]),
  value: z.number(),
  applies_to: z.enum(["all", "chosen", "each"]),
  target_count: z.number().default(0),
  targets: z.array(codeTargetSchema).default([]),
  min_order_rupees: z.number(),
  max_uses: z.number().nullable(),
  max_per_person: z.number(),
  starts_at: z.string().nullable(),
  ends_at: z.string().nullable(),
  first_order_only: z.boolean(),
  // The store's bag shows the code by itself to shoppers who can use it (owner, 27 Dec 2026).
  offered: z.boolean().default(false),
  active: z.boolean(),
  creator: z.string(),
  note: z.string(),
  version: z.number(),
  updated_by_name: z.string(),
  updated_at: z.string(),
  // Paid orders with the code, not cancelled or refunded (Phase 7e); what they came to, only for roles that see money.
  uses: z.number().default(0),
  sales_paise: z.number().nullable().optional(),
  // A batch of one-off codes (7e2): how many it holds, and how many of them were used.
  batch_size: z.number().nullable().default(null),
  codes_used: z.number().default(0),
  // The one shopper the code is kept for, null for everyone.
  for_person: codePersonSchema.nullable().default(null),
  // Only on the answer to a save that just kept the code for a shopper: the masked address it was emailed to, or why
  // the email did not go.
  emailed_to: z.string().default(""),
  email_problem: z.string().default(""),
});
export type DiscountCode = z.infer<typeof discountCodeSchema>;

export type DiscountInput = Pick<
  DiscountCode,
  "code" | "kind" | "value" | "applies_to" | "min_order_rupees" | "max_uses" | "max_per_person" | "starts_at" | "ends_at" | "first_order_only" | "offered" | "creator" | "note"
> & { targets: (Pick<CodeTarget, "product_id" | "variant_id"> & Partial<Pick<CodeTarget, "kind" | "value">>)[]; version: number; batch_size?: number | null; for_customer_id: string };

export const pickSizeSchema = z.object({
  product_id: z.string(),
  product_name: z.string(),
  variant_id: z.string(),
  label: z.string(),
  price_paise: z.number(),
  thumb_url: z.string().nullable().default(null),
});
export type PickSize = z.infer<typeof pickSizeSchema>;

export const discountKeys = {
  all: ["catalog", "discounts"] as const,
  list: () => [...discountKeys.all, "list"] as const,
  detail: (id: string) => [...discountKeys.all, "detail", id] as const,
  pickables: () => [...discountKeys.all, "pickable"] as const,
  pickable: (q: string) => [...discountKeys.pickables(), q] as const,
  shoppers: (q: string) => [...discountKeys.all, "shoppers", q] as const,
};

export function useDiscountCodes() {
  return useQuery({
    queryKey: discountKeys.list(),
    queryFn: ({ signal }) => apiGet("/v1/discounts", z.object({ items: z.array(discountCodeSchema) }), signal),
    staleTime: 30_000,
  });
}

/** One code with what it covers, named. */
export function useDiscountCode(id: string | null) {
  return useQuery({
    queryKey: discountKeys.detail(id ?? ""),
    queryFn: ({ signal }) => apiGet(`/v1/discounts/${encodeURIComponent(id ?? "")}`, discountCodeSchema, signal),
    enabled: Boolean(id),
  });
}

/** Sizes to choose for a code, by product name or SKU. */
export function useDiscountPickable(q: string, enabled: boolean) {
  return useQuery({
    queryKey: discountKeys.pickable(q),
    queryFn: ({ signal }) => apiGet(`/v1/discounts/pickable?q=${encodeURIComponent(q)}`, z.object({ items: z.array(pickSizeSchema) }), signal),
    enabled,
    placeholderData: keepPreviousData,
  });
}

/** Shoppers with an account to keep a code for, by name, email, phone or an address they had an order sent to. */
export function useDiscountShoppers(q: string) {
  return useQuery({
    queryKey: discountKeys.shoppers(q),
    queryFn: ({ signal }) => apiGet(`/v1/discounts/shoppers?q=${encodeURIComponent(q)}`, z.object({ items: z.array(codePersonSchema) }), signal),
    placeholderData: keepPreviousData,
  });
}

function keep(qc: ReturnType<typeof useQueryClient>, saved: DiscountCode) {
  qc.setQueryData(discountKeys.detail(saved.id), saved);
  qc.setQueryData<{ items: DiscountCode[] }>(discountKeys.list(), (old) =>
    old ? { items: old.items.some((c) => c.id === saved.id) ? old.items.map((c) => (c.id === saved.id ? saved : c)) : [saved, ...old.items] } : old,
  );
  void qc.invalidateQueries({ queryKey: discountKeys.list() });
}

/** Makes a code (no id) or saves one over the version the editor read. */
export function useSaveDiscountCode() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: DiscountInput & { id?: string }) =>
      id ? apiSend("PUT", `/v1/discounts/${encodeURIComponent(id)}`, body, discountCodeSchema) : apiSend("POST", "/v1/discounts", body, discountCodeSchema),
    onSuccess: (saved) => keep(qc, saved),
  });
}

export const codeIdeaSchema = z.object({ code: z.string(), why: z.string() });
export type CodeIdea = z.infer<typeof codeIdeaSchema>;
/** What code ideas are asked from: the first three answers of New code and what the code is for. */
export type CodeAsk = { kind: "percent" | "flat"; value: number; batch_size: number | null; story: string };

/** Code ideas from the Code ideas bot (owner, 9 Dec 2026). Nothing is saved. */
export function useCodeIdeas() {
  return useMutation({
    mutationFn: (ask: CodeAsk) =>
      apiSend("POST", "/v1/discounts/code-ideas", ask, z.object({ ideas: z.array(codeIdeaSchema), name: z.string().default("") }), { timeoutMs: 55_000 }),
  });
}

/** Switches a code on or off, at once. */
export function useSetDiscountCodeActive() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, active }: { id: string; active: boolean }) =>
      apiSend("POST", `/v1/discounts/${encodeURIComponent(id)}/active`, { active }, discountCodeSchema),
    onSuccess: (saved) => keep(qc, saved),
  });
}

/** Saves a batch's codes as a spreadsheet, a PDF or Markdown (7e2). Asks for a fresh code first (the dialog opens by itself). */
export function useDownloadBatchCodes() {
  return useMutation({
    mutationFn: async ({ id, format }: { id: string; format: DownloadFormat }) =>
      saveDownload(await apiDownload(`/v1/discounts/${encodeURIComponent(id)}/codes?format=${format}`)),
  });
}
