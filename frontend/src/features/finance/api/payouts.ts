"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { newsKeys } from "@/features/news/api/hooks";
import { apiGet, apiSend, noContent } from "@/lib/api/client";

/** Razorpay payouts (Phase 10): Razorpay's record of the money it paid into the bank, matched to orders and refunds. */

const itemSchema = z.object({
  key: z.string(),
  kind: z.enum(["not_ours", "amount_differs", "not_paid_out", "payout_failed", "adjustment", "sync_problem"]),
  /** The Razorpay row's type when the item can be marked reviewed. */
  type: z.string(),
  line: z.string(),
  at: z.string(),
  order_id: z.string(),
  order_number: z.string(),
  entity_id: z.string(),
});
export type LookItem = z.infer<typeof itemSchema>;

const payoutLineSchema = z.object({
  id: z.string(),
  amount_paise: z.number(),
  status: z.string(),
  utr: z.string(),
  paid_at: z.string(),
  payments: z.number(),
  refunds: z.number(),
  fee_paise: z.number(),
});
export type PayoutLine = z.infer<typeof payoutLineSchema>;

const viewSchema = z.object({
  month: z.object({ month: z.string(), paid_in_paise: z.number(), fee_paise: z.number(), tax_paise: z.number(), refunds_paise: z.number() }),
  needs_look: z.array(itemSchema),
  payouts: z.array(payoutLineSchema),
  sync: z.object({ last_ok_at: z.string().nullable(), last_problem: z.string(), keys: z.enum(["live", "test", "none"]) }),
});
export type PayoutsView = z.infer<typeof viewSchema>;

const rowSchema = z.object({
  type: z.string(),
  entity_id: z.string(),
  amount_paise: z.number(),
  debit_paise: z.number(),
  credit_paise: z.number(),
  fee_paise: z.number(),
  tax_paise: z.number(),
  method: z.string(),
  at: z.string(),
  settled_at: z.string().nullable(),
  store_amount_paise: z.number().nullable(),
  order_id: z.string(),
  order_number: z.string(),
});
export type PayoutRow = z.infer<typeof rowSchema>;

const payoutSchema = payoutLineSchema.extend({ rows: z.array(rowSchema) });
export type Payout = z.infer<typeof payoutSchema>;

const checkSchema = z.object({ rows: z.number(), payouts: z.number(), problem: z.string() });

export const payoutKeys = {
  all: ["finance", "payouts"] as const,
  view: (month: string) => [...payoutKeys.all, "view", month] as const,
  one: (id: string) => [...payoutKeys.all, "one", id] as const,
};

export function usePayouts(month: string) {
  return useQuery({
    queryKey: payoutKeys.view(month),
    queryFn: ({ signal }) => apiGet(`/v1/payouts?month=${encodeURIComponent(month)}`, viewSchema, signal),
    placeholderData: keepPreviousData,
  });
}

export function usePayout(id: string) {
  return useQuery({ queryKey: payoutKeys.one(id), queryFn: ({ signal }) => apiGet(`/v1/payouts/${encodeURIComponent(id)}`, payoutSchema, signal) });
}

/** Check now: Razorpay is read at once; the page and the dots are read again. */
export function useCheckPayouts() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", "/v1/payouts/check", {}, checkSchema, { timeoutMs: 60_000 }),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: payoutKeys.all });
      void qc.invalidateQueries({ queryKey: newsKeys.all });
    },
  });
}

/** A row that needs a look (an adjustment, a payment or refund), looked at and marked reviewed for everyone. */
export function useMarkReviewed() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ type, entityId }: { type: string; entityId: string }) =>
      apiSend("POST", `/v1/payouts/rows/${encodeURIComponent(type)}/${encodeURIComponent(entityId)}/reviewed`, {}, noContent),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: payoutKeys.all });
      void qc.invalidateQueries({ queryKey: newsKeys.all });
    },
  });
}
