"use client";

import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { apiDownload, apiGet, saveDownload } from "@/lib/api/client";

/** GST returns (13c-6): a month's invoices, credit notes, receipts and refund vouchers as GSTR-1 and GSTR-3B ask for them. */

const tax = {
  taxable_paise: z.number(),
  igst_paise: z.number(),
  cgst_paise: z.number(),
  sgst_paise: z.number(),
};
const taxSchema = z.object(tax);
const invoiceRate = z.object({
  gstin: z.string().default(""),
  buyer: z.string().default(""),
  number: z.string(),
  date: z.string(),
  invoice_paise: z.number(),
  place_of_supply: z.string(),
  place_name: z.string(),
  rate_bp: z.number(),
  ...tax,
});
/** A credit note at one rate (Table 9B), in positive figures; the other tables are shown net of it. */
const noteRate = z.object({
  gstin: z.string().default(""),
  buyer: z.string().default(""),
  number: z.string(),
  date: z.string(),
  invoice: z.string(),
  invoice_date: z.string(),
  note_paise: z.number(),
  place_of_supply: z.string(),
  place_name: z.string(),
  rate_bp: z.number(),
  ...tax,
});
const stateRate = z.object({
  place_of_supply: z.string(),
  place_name: z.string(),
  rate_bp: z.number(),
  ...tax,
});
const hsnRow = z.object({
  hsn: z.string(),
  description: z.string(),
  unit: z.string(),
  quantity: z.number(),
  rate_bp: z.number(),
  total_paise: z.number(),
  ...tax,
});

export const gstReturnSchema = z.object({
  month: z.string(),
  invoices: z.number(),
  total: taxSchema,
  credit_notes: z.number(),
  credited: taxSchema,
  b2b: z.array(invoiceRate),
  b2cl: z.array(invoiceRate),
  cdnr: z.array(noteRate),
  cdnur: z.array(noteRate),
  b2cs: z.array(stateRate),
  nil: z.array(z.object({ kind: z.string(), paise: z.number() })),
  hsn_b2b: z.array(hsnRow),
  hsn_b2c: z.array(hsnRow),
  docs: z.array(
    z.object({
      nature: z.string(),
      from: z.string(),
      to: z.string(),
      total: z.number(),
      cancelled: z.number(),
    }),
  ),
  gstr3b: z.object({
    taxable: taxSchema,
    nil_paise: z.number(),
    unregistered: z.array(
      z.object({
        place_of_supply: z.string(),
        place_name: z.string(),
        taxable_paise: z.number(),
        igst_paise: z.number(),
      }),
    ),
  }),
});
export type GstReturn = z.infer<typeof gstReturnSchema>;
export type InvoiceRate = z.infer<typeof invoiceRate>;
export type NoteRate = z.infer<typeof noteRate>;
export type StateRate = z.infer<typeof stateRate>;
export type HsnRow = z.infer<typeof hsnRow>;

export const gstReturnKeys = {
  all: ["gst-returns"] as const,
  month: (m: string) => ["gst-returns", m] as const,
};

export function useGstReturn(month: string) {
  return useQuery({
    queryKey: gstReturnKeys.month(month),
    queryFn: ({ signal }) =>
      apiGet(
        `/v1/finance/gst-returns?month=${encodeURIComponent(month)}`,
        gstReturnSchema,
        signal,
      ),
    placeholderData: keepPreviousData,
  });
}

/** Saves the month's GSTR-1 files. Asks for a fresh code first (the dialog opens by itself). */
export function useDownloadGstReturn(month: string) {
  return useMutation({
    mutationFn: async () =>
      saveDownload(
        await apiDownload(
          `/v1/finance/gst-returns/download?month=${encodeURIComponent(month)}`,
        ),
      ),
  });
}
