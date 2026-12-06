"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet } from "@/lib/api/client";

const paise = z.number();
const maybe = z.number().nullable();

export const totalsSchema = z.object({
  sales_paise: paise,
  credit_paise: paise,
  cost_paise: paise,
  cm1_paise: paise,
  fee_paise: paise,
  refund_paise: paise,
  cm2_paise: paise,
  cm2_sales_paise: paise,
  lines: z.number(),
  pieces: z.number(),
  unknown_cost: z.number(),
  fee_unknown: z.number(),
});
export type Totals = z.infer<typeof totalsSchema>;

export const groupSchema = totalsSchema.extend({ key: z.string(), label: z.string(), link: z.string() });
export type Group = z.infer<typeof groupSchema>;

export const marginLineSchema = z.object({
  invoice_id: z.string(),
  invoice: z.string(),
  day: z.string(),
  source: z.string(),
  order_id: z.string(),
  order_number: z.string(),
  product_id: z.string(),
  description: z.string(),
  pieces: z.number(),
  sale_paise: paise,
  cost_paise: maybe,
});
export type MarginLine = z.infer<typeof marginLineSchema>;

export const marginSchema = z.object({
  from: z.string(),
  to: z.string(),
  totals: totalsSchema,
  days: z.array(groupSchema),
  orders: z.array(groupSchema),
  sizes: z.array(groupSchema),
  batches: z.array(groupSchema),
  unknown: z.array(marginLineSchema),
});
export type Margin = z.infer<typeof marginSchema>;

/** Contribution margin for a range of days (Phase 13b). The page keeps the last answer while a new range loads. */
export function useMargin(from: string, to: string) {
  return useQuery({
    queryKey: ["margin", from, to] as const,
    queryFn: ({ signal }) => apiGet(`/v1/margin?from=${from}&to=${to}`, marginSchema, signal),
    placeholderData: keepPreviousData,
  });
}
