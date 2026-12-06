"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { ApiError, apiGet, apiSend } from "@/lib/api/client";

import { bisSchema, vendorKeys } from "./vendors";

/**
 * Purchase orders (Phase 12a): an order to a vendor for pieces of some sizes, at a price a piece before GST, by an
 * expected day, optionally filling one batch. Prices are null for someone who may not see purchase costs.
 */

export const PO_STATES = ["draft", "ordered", "received", "closed_short", "cancelled"] as const;
export type POState = (typeof PO_STATES)[number];

const lineSchema = z.object({
  variant_id: z.string(),
  product_id: z.string(),
  product_name: z.string(),
  sku: z.string(),
  size: z.string(),
  colour: z.string(),
  quantity: z.number(),
  price_paise: z.number().nullable(),
  /** How many came in (12b1). */
  received: z.number(),
  /** Its price a piece with the order's freight and packing in (12b2); null without purchase costs. */
  landed_paise: z.number().nullable(),
});
export type POLine = z.infer<typeof lineSchema>;

export const poSchema = z.object({
  id: z.string(),
  number: z.string(),
  state: z.enum(PO_STATES),
  vendor_id: z.string(),
  vendor_name: z.string(),
  vendor_active: z.boolean(),
  /** The maker's BIS line today (12d). */
  bis: bisSchema.nullable(),
  batch_id: z.string(),
  batch_label: z.string(),
  expected_on: z.string(),
  late: z.boolean(),
  note: z.string(),
  ordered_at: z.string().nullable(),
  ordered_by_name: z.string(),
  end_reason: z.string(),
  ended_at: z.string().nullable(),
  ended_by_name: z.string(),
  version: z.number(),
  created_by_name: z.string(),
  created_at: z.string(),
  updated_by_name: z.string(),
  updated_at: z.string(),
  lines: z.array(lineSchema),
  pieces: z.number(),
  received: z.number(),
  value_paise: z.number().nullable(),
  // The maker has no GSTIN and the goods are over the e-way bill limit, so NORAVÉ makes it for them coming in (13e).
  eway_incoming: z.boolean().default(false),
  /** What was paid against it (12b2); null without purchase costs. */
  money: z
    .object({
      goods_paise: z.number(),
      extras_paise: z.number(),
      expenses: z.array(z.object({ id: z.string(), day: z.string(), vendor_name: z.string(), part: z.string(), total_paise: z.number() })),
    })
    .nullable(),
  /** May bring its pieces into stock: owners, admins and operations, for an order that fills no batch. */
  can_receive: z.boolean(),
  can_manage: z.boolean(),
});
export type PO = z.infer<typeof poSchema>;

const rowSchema = z.object({
  id: z.string(),
  number: z.string(),
  state: z.enum(PO_STATES),
  vendor_name: z.string(),
  batch_label: z.string(),
  expected_on: z.string(),
  late: z.boolean(),
  lines: z.number(),
  pieces: z.number(),
  value_paise: z.number().nullable(),
});
export type PORow = z.infer<typeof rowSchema>;

const listSchema = z.object({ items: z.array(rowSchema), total: z.number(), amounts: z.boolean(), can_manage: z.boolean() });

const formSchema = z.object({
  vendors: z.array(z.object({ id: z.string(), name: z.string() })),
  batches: z.array(z.object({ id: z.string(), product_id: z.string(), label: z.string(), state: z.string() })),
  sizes: z.array(
    z.object({
      variant_id: z.string(),
      product_id: z.string(),
      product_name: z.string(),
      sku: z.string(),
      size: z.string(),
      colour: z.string(),
      orderable: z.boolean(),
      start_price_paise: z.number().nullable(),
      cost_vendor_id: z.string(),
    }),
  ),
});
export type POForm = z.infer<typeof formSchema>;
export type POSize = POForm["sizes"][number];

export type POInput = {
  version: number;
  vendor_id: string;
  batch_id: string;
  expected_on: string;
  note: string;
  lines: { variant_id: string; quantity: number; price_paise: number }[];
};
export type POFilters = { state: string; q: string; page: number; size: number };

export const poKeys = {
  all: ["finance", "purchase-orders"] as const,
  lists: () => [...poKeys.all, "list"] as const,
  list: (f: POFilters) => [...poKeys.lists(), f] as const,
  form: (self: string) => [...poKeys.all, "form", self] as const,
  details: () => [...poKeys.all, "detail"] as const,
  detail: (id: string) => [...poKeys.details(), id] as const,
  low: () => [...poKeys.all, "running-low"] as const,
};

// The sizes running low (12c): free to sell now at or under the low stock line, with what is on order and how many more
// bring each back above it. The price a new line starts at is null for people who do not see prices.
const lowSchema = z.object({
  items: z.array(
    z.object({
      variant_id: z.string(),
      product_id: z.string(),
      product_name: z.string(),
      sku: z.string(),
      size: z.string(),
      colour: z.string(),
      available: z.number(),
      line: z.number(),
      sold_30: z.number(),
      on_order: z.number(),
      suggest: z.number(),
      vendor_id: z.string(),
      vendor_name: z.string(),
      start_price_paise: z.number().nullable(),
    }),
  ),
  can_order: z.boolean(),
});
export type LowSize = z.infer<typeof lowSchema>["items"][number];

export function useRunningLow(enabled: boolean) {
  // Read afresh each time it opens: stock moves outside purchase orders too (sales, Arrived, Stock in).
  return useQuery({ queryKey: poKeys.low(), queryFn: ({ signal }) => apiGet("/v1/purchase-orders/running-low", lowSchema, signal), enabled, staleTime: 0 });
}

export function usePurchaseOrders(f: POFilters, enabled = true) {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) if (v !== "" && v !== undefined) qs.set(k, String(v));
  return useQuery({ queryKey: poKeys.list(f), queryFn: ({ signal }) => apiGet(`/v1/purchase-orders?${qs}`, listSchema, signal), placeholderData: keepPreviousData, enabled });
}

export function usePurchaseOrder(id: string) {
  return useQuery({ queryKey: poKeys.detail(id), queryFn: ({ signal }) => apiGet(`/v1/purchase-orders/${encodeURIComponent(id)}`, poSchema, signal) });
}

/** What the sheet picks from; self is the draft being changed ("" for a new one). Only for those who make POs. */
export function usePOForm(self: string, enabled: boolean) {
  return useQuery({
    queryKey: poKeys.form(self),
    queryFn: ({ signal }) => apiGet(`/v1/purchase-orders/form${self ? `?po=${encodeURIComponent(self)}` : ""}`, formSchema, signal),
    enabled,
  });
}

/** After any change: the PO as it is now, the list, the form's start prices, the vendor's POs and the batch's PO. */
function useSettle() {
  const qc = useQueryClient();
  return (x: PO) => {
    qc.setQueryData(poKeys.detail(x.id), x);
    void qc.invalidateQueries({ queryKey: [...poKeys.all, "form"] });
    void qc.invalidateQueries({ queryKey: vendorKeys.details() });
    void qc.invalidateQueries({ queryKey: ["batches"] });
    void qc.invalidateQueries({ queryKey: poKeys.low() });
    return qc.invalidateQueries({ queryKey: poKeys.lists() });
  };
}

/** Makes a draft (no id) or saves over a draft at its version. */
export function useSavePO() {
  const settle = useSettle();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string | null; body: POInput }) =>
      id ? apiSend("PUT", `/v1/purchase-orders/${encodeURIComponent(id)}`, body, poSchema) : apiSend("POST", "/v1/purchase-orders", body, poSchema),
    onSuccess: settle,
    onError: (e, { id }) => (e instanceof ApiError && e.status === 409 && id ? qc.invalidateQueries({ queryKey: poKeys.detail(id) }) : undefined),
  });
}

/** Orders (sends to the maker), cancels or closes short a PO at its version. */
export function usePOAction() {
  const settle = useSettle();
  const qc = useQueryClient();
  return useMutation({
    // bisOk is the person's yes to ordering footwear from a maker with no BIS licence in force (12d), after being asked.
    mutationFn: ({ id, action, version, reason, bisOk }: { id: string; action: "order" | "cancel" | "close-short"; version: number; reason?: string; bisOk?: boolean }) =>
      apiSend("POST", `/v1/purchase-orders/${encodeURIComponent(id)}/${action}`, { version, reason: reason ?? "", bis_ok: bisOk ?? false }, poSchema),
    onSuccess: settle,
    onError: (_e, { id }) => qc.invalidateQueries({ queryKey: poKeys.detail(id) }),
  });
}

/**
 * Brings pieces of an ordered PO into stock (12b1). The key is the save's own: sent again after a lost answer it adds
 * nothing twice. over is the person's yes to taking in more than was ordered. Stock changes too, so products refresh.
 */
export function useReceivePO() {
  const settle = useSettle();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, key, lines, over }: { id: string; key: string; lines: { variant_id: string; quantity: number }[]; over: boolean }) =>
      apiSend("POST", `/v1/purchase-orders/${encodeURIComponent(id)}/receive`, { key, lines, over }, poSchema),
    onSuccess: (x) => {
      // Stock changed: every product and size screen reads again.
      void qc.invalidateQueries({ queryKey: ["catalog"] });
      return settle(x);
    },
    // Refused (counted already, or changed by someone): the order shows what came in now.
    onError: (e, { id }) => (e instanceof ApiError && e.status === 409 ? qc.invalidateQueries({ queryKey: poKeys.detail(id) }) : undefined),
  });
}
