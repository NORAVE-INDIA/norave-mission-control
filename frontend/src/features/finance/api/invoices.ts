"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend, apiUrl, noContent } from "@/lib/api/client";

/** GST invoices (S6d, S6e): drafts, issuing, cancelling, the PDF, email and the one search box. Money is whole paise. */

export const lineInputSchema = z.object({
  product_id: z.string().nullable(),
  variant_id: z.string().nullable(),
  sku: z.string(),
  description: z.string(),
  hsn: z.string(),
  quantity: z.number(),
  unit: z.string(),
  price_paise: z.number(),
  discount_paise: z.number(),
  rate_bp: z.number(),
  over_rate_bp: z.number().nullable(),
  band_limit_paise: z.number().nullable(),
});
export type LineInput = z.infer<typeof lineInputSchema>;

const totalsSchema = z.object({ taxable_paise: z.number(), cgst_paise: z.number(), sgst_paise: z.number(), igst_paise: z.number(), total_paise: z.number() });
export type Totals = z.infer<typeof totalsSchema>;

const hsnRowSchema = z.object({ hsn: z.string(), rate_bp: z.number(), taxable_paise: z.number(), cgst_paise: z.number(), sgst_paise: z.number(), igst_paise: z.number() });
export type HsnRow = z.infer<typeof hsnRowSchema>;

const lineTaxSchema = z.object({ gross_paise: z.number(), rate_bp: z.number(), taxable_paise: z.number(), cgst_paise: z.number(), sgst_paise: z.number(), igst_paise: z.number() });
export type LineTax = z.infer<typeof lineTaxSchema>;

export const invoiceInputShape = {
  source: z.string(),
  reference: z.string(),
  invoice_date: z.string(),
  buyer_name: z.string(),
  buyer_gstin: z.string(),
  buyer_phone: z.string(),
  buyer_email: z.string(),
  bill_line1: z.string(),
  bill_line2: z.string(),
  bill_city: z.string(),
  bill_pincode: z.string(),
  bill_state: z.string(),
  ship_same: z.boolean(),
  ship_name: z.string(),
  ship_line1: z.string(),
  ship_line2: z.string(),
  ship_city: z.string(),
  ship_pincode: z.string(),
  ship_state: z.string(),
  notes: z.string(),
  lines: z.array(lineInputSchema),
};
export type InvoiceInput = z.infer<z.ZodObject<typeof invoiceInputShape>>;

const sellerSnapshotSchema = z.object({
  version: z.number(),
  legal_name: z.string(),
  trade_name: z.string(),
  gstin: z.string(),
  state_code: z.string(),
  state_name: z.string(),
  pan: z.string(),
  address_line1: z.string(),
  address_line2: z.string(),
  city: z.string(),
  pincode: z.string(),
  email: z.string(),
  phone: z.string(),
  signature_id: z.string().nullable(),
  signatory_name: z.string(),
  signatory_title: z.string(),
  terms: z.string(),
  footer: z.string(),
});
export type SellerSnapshot = z.infer<typeof sellerSnapshotSchema>;

export const invoiceSchema = z.object({
  ...invoiceInputShape,
  id: z.string(),
  status: z.enum(["draft", "issued", "cancelled", "discarded"]),
  number: z.string().nullable(),
  fy: z.string().nullable(),
  place_of_supply: z.string(),
  place_of_supply_name: z.string(),
  interstate: z.boolean(),
  totals: totalsSchema,
  amount_words: z.string(),
  saved_lines: z.array(lineInputSchema.extend({ barcode: z.string().nullish().transform((v) => v ?? ""), rate_applied_bp: z.number(), taxable_paise: z.number(), cgst_paise: z.number(), sgst_paise: z.number(), igst_paise: z.number(), total_paise: z.number() })),
  hsn_summary: z.array(hsnRowSchema),
  seller: sellerSnapshotSchema.nullable(),
  cancel_reason: z.string().nullable(),
  created_by_name: z.string(),
  created_at: z.string(),
  updated_by_name: z.string(),
  updated_at: z.string(),
  issued_by_name: z.string().nullable(),
  issued_at: z.string().nullable(),
  cancelled_by_name: z.string().nullable(),
  cancelled_at: z.string().nullable(),
  events: z.array(z.object({ kind: z.string(), detail: z.string(), actor_name: z.string(), at: z.string() })),
  email_ready: z.boolean().default(false),
  // Over its e-way bill limit, so the parcel needs one before it ships (13e).
  eway_needed: z.boolean().default(false),
  issue: z
    .object({
      next_number: z.string(),
      today: z.string(),
      min_date: z.string(),
      missing: z.record(z.string(), z.string()),
      blocker: z.string(),
      duplicate: z.string().nullable(),
    })
    .nullable(),
});
export type Invoice = z.infer<typeof invoiceSchema>;

const rowSchema = z.object({
  id: z.string(),
  status: z.enum(["draft", "issued", "cancelled", "discarded"]),
  source: z.string(),
  reference: z.string(),
  number: z.string().nullable(),
  invoice_date: z.string().nullable(),
  buyer_name: z.string(),
  total_paise: z.number(),
  updated_at: z.string(),
  issued_at: z.string().nullable(),
  eway_needed: z.boolean().default(false),
});
export type InvoiceRow = z.infer<typeof rowSchema>;
const listSchema = z.object({ items: z.array(rowSchema), total: z.number(), page: z.number(), size: z.number() });

export const previewSchema = z.object({
  place_of_supply: z.string(),
  place_of_supply_name: z.string(),
  seller_state: z.string(),
  interstate: z.boolean(),
  lines: z.array(lineTaxSchema),
  totals: totalsSchema,
  amount_words: z.string(),
  hsn_summary: z.array(hsnRowSchema),
});
export type InvoicePreview = z.infer<typeof previewSchema>;

const productSizeSchema = z.object({
  product_id: z.string(),
  variant_id: z.string(),
  description: z.string(),
  product_name: z.string(),
  size_label: z.string(),
  sku: z.string(),
  hsn: z.string(),
  unit: z.string(),
  price_paise: z.number(),
  rate_bp: z.number().nullable(),
  over_rate_bp: z.number().nullable(),
  band_limit_paise: z.number().nullable(),
  problem: z.string(),
  draft: z.boolean(),
});
export type ProductSize = z.infer<typeof productSizeSchema>;

export type InvoiceFilters = { q: string; status: string; from: string; to: string; page: number; size: number };

export const invoiceKeys = {
  all: ["finance", "invoices"] as const,
  lists: () => [...invoiceKeys.all, "list"] as const,
  list: (f: InvoiceFilters) => [...invoiceKeys.lists(), f] as const,
  details: () => [...invoiceKeys.all, "detail"] as const,
  detail: (id: string) => [...invoiceKeys.details(), id] as const,
  products: (q: string) => [...invoiceKeys.all, "products", q] as const,
};

export function useInvoices(f: InvoiceFilters) {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) if (v !== "" && v !== undefined) qs.set(k, String(v));
  return useQuery({
    queryKey: invoiceKeys.list(f),
    queryFn: ({ signal }) => apiGet(`/v1/finance/invoices?${qs}`, listSchema, signal),
    placeholderData: keepPreviousData,
  });
}

export function useInvoice(id: string) {
  return useQuery({ queryKey: invoiceKeys.detail(id), queryFn: ({ signal }) => apiGet(`/v1/finance/invoices/${encodeURIComponent(id)}`, invoiceSchema, signal) });
}

export function useInvoiceProducts(q: string, enabled: boolean) {
  return useQuery({
    queryKey: invoiceKeys.products(q),
    queryFn: ({ signal }) => apiGet(`/v1/finance/invoices/products?q=${encodeURIComponent(q)}`, z.object({ items: z.array(productSizeSchema) }), signal),
    enabled,
    placeholderData: keepPreviousData,
  });
}

/** The live totals while the form is filled in. Nothing is saved. */
export function useInvoicePreview(body: InvoiceInput | null) {
  return useQuery({
    queryKey: [...invoiceKeys.all, "preview", body] as const,
    queryFn: ({ signal }) => apiSend("POST", "/v1/finance/invoices/preview", body, previewSchema, { signal }),
    enabled: body !== null,
    placeholderData: keepPreviousData,
    retry: false,
  });
}

function useInvoiceMutation<V>(fn: (v: V) => Promise<Invoice>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (inv) => {
      qc.setQueryData(invoiceKeys.detail(inv.id), inv);
      void qc.invalidateQueries({ queryKey: invoiceKeys.lists() });
    },
  });
}

export function useCreateInvoice() {
  return useInvoiceMutation((body: InvoiceInput) => apiSend("POST", "/v1/finance/invoices", body, invoiceSchema));
}

export function useSaveInvoice() {
  return useInvoiceMutation(({ id, body }: { id: string; body: InvoiceInput }) => apiSend("PUT", `/v1/finance/invoices/${encodeURIComponent(id)}`, body, invoiceSchema));
}

export function useIssueInvoice() {
  return useInvoiceMutation((id: string) => apiSend("POST", `/v1/finance/invoices/${encodeURIComponent(id)}/issue`, undefined, invoiceSchema, { timeoutMs: 30_000 }));
}

export function useCancelInvoice(id: string) {
  return useInvoiceMutation((reason: string) => apiSend("POST", `/v1/finance/invoices/${encodeURIComponent(id)}/cancel`, { reason }, invoiceSchema));
}

/** Emails the issued invoice's PDF to an address. */
export function useEmailInvoice(id: string) {
  return useInvoiceMutation((to: string) => apiSend("POST", `/v1/finance/invoices/${encodeURIComponent(id)}/email`, { to }, invoiceSchema));
}

/** The PDF, streamed by Mission Control behind sign in. view opens it in the browser instead of saving it. */
export function invoicePdfUrl(id: string, view = false): string {
  return apiUrl(`/v1/finance/invoices/${encodeURIComponent(id)}/pdf${view ? "?view=1" : ""}`);
}

export function useDiscardInvoice(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", `/v1/finance/invoices/${encodeURIComponent(id)}/discard`, undefined, noContent),
    onSuccess: () => qc.invalidateQueries({ queryKey: invoiceKeys.all }),
  });
}

/** An empty form for a new invoice. */
export function blankInvoice(source = "blank"): InvoiceInput {
  return {
    source, reference: "", invoice_date: "", buyer_name: "", buyer_gstin: "", buyer_phone: "", buyer_email: "",
    bill_line1: "", bill_line2: "", bill_city: "", bill_pincode: "", bill_state: "", ship_same: true, ship_name: "",
    ship_line1: "", ship_line2: "", ship_city: "", ship_pincode: "", ship_state: "", notes: "", lines: [],
  };
}

/** The form fields of a saved invoice. */
export function inputOf(inv: Invoice): InvoiceInput {
  const out = blankInvoice();
  for (const k of Object.keys(out) as (keyof InvoiceInput)[]) (out as Record<string, unknown>)[k] = inv[k];
  return out;
}

export const UNITS = [
  { value: "NOS", label: "Pieces" },
  { value: "PRS", label: "Pairs" },
  { value: "SET", label: "Sets" },
] as const;

export const RATES = [0, 300, 500, 1200, 1800, 2800].map((bp) => ({ value: String(bp), label: `${bp / 100}%` }));

export const STATUS_LABEL: Record<Invoice["status"], string> = { draft: "Draft", issued: "Issued", cancelled: "Cancelled", discarded: "Discarded" };
export const SOURCE_LABEL: Record<string, string> = { blank: "Blank", product: "From products", order: "Store order", amazon_order: "Amazon order" };
