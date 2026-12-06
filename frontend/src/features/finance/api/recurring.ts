"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { ApiError, apiGet, apiSend } from "@/lib/api/client";

import { expenseKeys } from "./expenses";

/**
 * Recurring costs (Phase 11c): a cost that comes every month, added as an expense by itself on its day (IST), once.
 * Pause keeps the next due day; resume starts again from today; end stops it for good.
 */

const recurringSchema = z.object({
  id: z.string(),
  vendor_name: z.string(),
  vendor_gstin: z.string(),
  vendor_id: z.string(),
  category_id: z.string(),
  category_name: z.string(),
  description: z.string(),
  payment_mode: z.string(),
  paid_by: z.enum(["company", "partner"]),
  paid_by_partner: z.string(),
  paid_by_name: z.string(),
  taxable_paise: z.number(),
  cgst_paise: z.number(),
  sgst_paise: z.number(),
  igst_paise: z.number(),
  cess_paise: z.number(),
  total_paise: z.number(),
  day_of_month: z.number(),
  starts_on: z.string(),
  ends_on: z.string(),
  next_due: z.string(),
  state: z.enum(["active", "paused", "ended"]),
  paused_at: z.string().nullable(),
  /** Why it paused itself; empty when a person paused it. */
  pause_reason: z.string(),
  /** The last month added, 2026-12; empty before the first. */
  last_month: z.string(),
  version: z.number(),
  updated_by_name: z.string(),
  updated_at: z.string(),
  can_change: z.boolean(),
});
export type Recurring = z.infer<typeof recurringSchema>;

const listSchema = z.object({ items: z.array(recurringSchema) });

export type RecurringInput = {
  version: number;
  vendor_name: string;
  vendor_gstin: string;
  vendor_id: string;
  category_id: string;
  description: string;
  payment_mode: string;
  paid_by: "company" | "partner";
  paid_by_partner: string;
  taxable_paise: number;
  cgst_paise: number;
  sgst_paise: number;
  igst_paise: number;
  cess_paise: number;
  total_paise: number;
  day_of_month: number;
  starts_on: string;
  ends_on: string;
};

export const recurringKeys = { all: [...expenseKeys.all, "recurring"] as const };

export function useRecurring() {
  return useQuery({ queryKey: recurringKeys.all, queryFn: ({ signal }) => apiGet("/v1/expenses/recurring", listSchema, signal) });
}

/** Adds (no id) or saves over a recurring cost; the answer is the whole list again. */
export function useSaveRecurring() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string | null; body: RecurringInput }) =>
      id ? apiSend("PUT", `/v1/expenses/recurring/${encodeURIComponent(id)}`, body, listSchema) : apiSend("POST", "/v1/expenses/recurring", body, listSchema),
    onSuccess: (out) => qc.setQueryData(recurringKeys.all, out),
    onError: (e) => (e instanceof ApiError && e.status === 409 ? qc.invalidateQueries({ queryKey: recurringKeys.all }) : undefined),
  });
}

export function useRecurringState() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, action, version }: { id: string; action: "pause" | "resume" | "end"; version: number }) =>
      apiSend("POST", `/v1/expenses/recurring/${encodeURIComponent(id)}/state`, { action, version }, listSchema),
    onSuccess: (out) => qc.setQueryData(recurringKeys.all, out),
    onError: () => qc.invalidateQueries({ queryKey: recurringKeys.all }),
  });
}
