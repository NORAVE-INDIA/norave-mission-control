"use client";

import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import { z } from "zod";

import type { DownloadFormat } from "@/components/shared/download-menu";
import { apiDownload, apiGet, saveDownload } from "@/lib/api/client";

const categorySchema = z.object({ id: z.string(), name: z.string(), cost_paise: z.number(), bills: z.number() });

export const pnlMonthSchema = z.object({
  month: z.string(),
  sales_paise: z.number(),
  credit_paise: z.number(),
  net_sales_paise: z.number(),
  cost_paise: z.number(),
  cost_unknown: z.number(),
  gross_paise: z.number(),
  fees_paise: z.number(),
  expenses: z.array(categorySchema),
  running_paise: z.number(),
  profit_paise: z.number(),
  razorpay_bill: z.boolean(),
  cash_in_paise: z.number(),
  cash_out_paise: z.number(),
  stock_bought_paise: z.number(),
});
export type PnlMonth = z.infer<typeof pnlMonthSchema>;

export const pnlSchema = z.object({
  year: z.number(),
  label: z.string(),
  from: z.string(),
  to: z.string(),
  months: z.array(pnlMonthSchema),
  total: pnlMonthSchema,
});
export type Pnl = z.infer<typeof pnlSchema>;

/** One financial year of profit and loss (13c), by the April it starts in. Keeps the last year while another loads. */
export function usePnl(year: number) {
  return useQuery({
    queryKey: ["pnl", year] as const,
    queryFn: ({ signal }) => apiGet(`/v1/pnl?year=${year}`, pnlSchema, signal),
    placeholderData: keepPreviousData,
  });
}

/** Saves the year for the CA as a PDF, a spreadsheet or Markdown. Asks for a fresh code first (the dialog opens by itself). */
export function useDownloadPnl() {
  return useMutation({
    mutationFn: async ({ year, format }: { year: number; format: DownloadFormat }) => saveDownload(await apiDownload(`/v1/pnl/download?year=${year}&format=${format}`)),
  });
}
