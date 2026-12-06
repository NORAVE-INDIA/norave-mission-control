"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

import { creditSchema, expenseKeys, expenseSchema } from "./expenses";

/**
 * Input credit (Phase 11d): a month's bills with GST and where each one's credit stands. Owners, admins and finance see
 * the month and mark a bill seen in GSTR-2B or blocked by hand.
 */

const lineSchema = z.object({
  id: z.string(),
  day: z.string(),
  vendor_name: z.string(),
  bill_number: z.string(),
  category_name: z.string(),
  gst_paise: z.number(),
  credit: creditSchema,
});
export type CreditLine = z.infer<typeof lineSchema>;

const monthSchema = z.object({
  month: z.string(),
  claimable_paise: z.number(),
  waiting_paise: z.number(),
  blocked_paise: z.number(),
  /** The GST on Razorpay's fees that month, waiting for its monthly invoice. */
  razorpay_paise: z.number(),
  lines: z.array(lineSchema),
  more: z.boolean(),
});
export type CreditMonth = z.infer<typeof monthSchema>;

export function useCreditMonth(month: string) {
  return useQuery({
    queryKey: [...expenseKeys.credits(), month],
    queryFn: ({ signal }) => apiGet(`/v1/expenses/credit?month=${encodeURIComponent(month)}`, monthSchema, signal),
    placeholderData: keepPreviousData,
  });
}

/** Marks a bill seen in a GSTR-2B month, blocked, or neither (""); the month and the expense are read again. */
export function useSetCredit() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, state, month }: { id: string; state: "seen" | "blocked" | ""; month?: string }) =>
      apiSend("PUT", `/v1/expenses/${encodeURIComponent(id)}/credit`, { state, month: month ?? "" }, expenseSchema),
    onSuccess: (x) => {
      qc.setQueryData(expenseKeys.detail(x.id), x);
      return qc.invalidateQueries({ queryKey: expenseKeys.credits() });
    },
    // Refused (someone changed the bill meanwhile): the month shows it as it is now.
    onError: () => qc.invalidateQueries({ queryKey: expenseKeys.credits() }),
  });
}
