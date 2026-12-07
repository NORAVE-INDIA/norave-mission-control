"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { uploadTicketSchema } from "@/features/media/api/schemas";
import { putFile } from "@/features/media/lib/put-file";
import { ApiError, apiDownload, apiGet, apiSend, apiUrl, noContent, saveDownload } from "@/lib/api/client";

/** Expenses (Phase 9b): the company's costs, each split between the partners when saved and never removed. */

const shareSchema = z.object({ partner_id: z.string(), name: z.string(), weight: z.number(), amount_paise: z.number() });
export type ExpenseShare = z.infer<typeof shareSchema>;

export const billSchema = z.object({
  id: z.string(),
  file_name: z.string(),
  kind: z.enum(["pdf", "photo"]),
  added_by_name: z.string(),
  added_at: z.string().nullable(),
});
export type ExpenseBill = z.infer<typeof billSchema>;

/** A checked bill waiting for its expense to be saved, and the expense the same file is already on, if any. */
export const waitingBillSchema = billSchema.extend({ same_as: z.object({ expense_id: z.string(), vendor_name: z.string() }).optional() });
export type WaitingBill = z.infer<typeof waitingBillSchema>;

/** Where an expense's GST credit stands (11d); state "" when it has no GST. */
export const creditSchema = z.object({
  state: z.enum(["", "blocked", "no_gstin", "reverse_charge", "waiting_bill", "waiting", "seen"]),
  by_hand: z.boolean(),
  set_by_name: z.string(),
  /** The GSTR-2B month it was seen in, 2026-11. */
  month: z.string(),
});
export type Credit = z.infer<typeof creditSchema>;

export const expenseSchema = z.object({
  id: z.string(),
  status: z.enum(["recorded", "deleted"]),
  expense_date: z.string(),
  bill_date: z.string(),
  vendor_name: z.string(),
  vendor_gstin: z.string(),
  vendor_id: z.string(),
  bill_number: z.string(),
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
  place_of_supply: z.string(),
  reverse_charge: z.boolean(),
  input_credit: z.string(),
  credit: creditSchema,
  split_mode: z.enum(["shares", "percent", "amount"]),
  partner_revision: z.number(),
  notes: z.string(),
  version: z.number(),
  created_by_name: z.string(),
  created_at: z.string(),
  updated_by_name: z.string(),
  updated_at: z.string(),
  deleted_by_name: z.string().optional(),
  deleted_at: z.string().optional(),
  delete_reason: z.string().optional(),
  shares: z.array(shareSchema),
  bills: z.array(billSchema),
  can_change: z.boolean(),
  /** The purchase order it pays (12b2), PO-0007, and goods or extra (freight and packing); empty when none. */
  purchase_order_id: z.string(),
  purchase_order_number: z.string(),
  purchase_part: z.string(),
});
export type Expense = z.infer<typeof expenseSchema>;

const lineSchema = z.object({
  id: z.string(),
  expense_date: z.string(),
  vendor_name: z.string(),
  bill_number: z.string(),
  category_name: z.string(),
  description: z.string(),
  paid_by: z.enum(["company", "partner"]),
  paid_by_name: z.string(),
  total_paise: z.number(),
  gst_paise: z.number(),
  shares: z.array(shareSchema),
});
export type ExpenseLine = z.infer<typeof lineSchema>;

const categorySchema = z.object({ id: z.string(), name: z.string(), input_credit: z.string() });
export type ExpenseCategory = z.infer<typeof categorySchema>;

const partnerNowSchema = z.object({ id: z.string(), name: z.string(), share_bp: z.number(), me: z.boolean() });
export type PartnerNow = z.infer<typeof partnerNowSchema>;

/** An active vendor the form picks from (Phase 11a); picking one fills the name and GSTIN. */
const vendorPickSchema = z.object({ id: z.string(), name: z.string(), gstin: z.string() });
export type VendorPick = z.infer<typeof vendorPickSchema>;

const listSchema = z.object({
  items: z.array(lineSchema),
  total: z.number(),
  month: z.object({ month: z.string(), total_paise: z.number(), gst_paise: z.number(), share_paise: z.number().nullable(), expenses: z.number(),
    /** The month's spend per category, largest first (9e3). */
    by_category: z.array(z.object({ category_id: z.string(), name: z.string(), total_paise: z.number(), expenses: z.number() })),
  }),
  categories: z.array(categorySchema),
  partners: z.array(partnerNowSchema),
  vendors: z.array(vendorPickSchema),
  /** Scan a bill (9e2) can read a photo now: storage and a Groq key are there. */
  scan_ready: z.boolean(),
  /** The orders an expense may name (12b2); null for someone who does not see purchase orders. */
  purchase_orders: z.array(z.object({ id: z.string(), number: z.string(), vendor_name: z.string() })).nullable(),
  /** Quick add (9e1): the last payees with their last category, and how the person asking paid last. */
  recent: z.object({ payees: z.array(z.object({ name: z.string(), vendor_id: z.string(), category_id: z.string() })), payment_mode: z.string() }),
  revision: z.number(),
  equal: z.boolean(),
});
export type ExpenseList = z.infer<typeof listSchema>;

export type SplitMode = Expense["split_mode"];
export type ExpenseInput = {
  version: number;
  partner_revision: number;
  expense_date: string;
  bill_date: string;
  vendor_name: string;
  vendor_gstin: string;
  /** One of the vendors, or empty; the name typed is kept as saved either way. */
  vendor_id: string;
  bill_number: string;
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
  place_of_supply: string;
  reverse_charge: boolean;
  input_credit: string;
  split_mode: SplitMode;
  split: { partner_id: string; value: number }[];
  notes: string;
  confirm_duplicate: boolean;
  /** The person's own waiting bills to put on, and saved bills to take off (they are kept). */
  add_bills: string[];
  remove_bills: string[];
  /** The order it pays and goods or extra (12b2); left out by Quick add. */
  purchase_order_id?: string;
  purchase_part?: string;
};

export type ExpenseFilters = { month: string; category: string; partner: string; q: string; page: number; size: number };

export const expenseKeys = {
  all: ["finance", "expenses"] as const,
  balances: () => [...expenseKeys.all, "balances"] as const,
  credits: () => [...expenseKeys.all, "credit"] as const,
  lists: () => [...expenseKeys.all, "list"] as const,
  list: (f: ExpenseFilters) => [...expenseKeys.lists(), f] as const,
  details: () => [...expenseKeys.all, "detail"] as const,
  detail: (id: string) => [...expenseKeys.details(), id] as const,
};

export type MonthFormat = "pdf" | "csv" | "md";

/** Saves a month of expenses as a file on this device (9e3): the printed report, a spreadsheet or Markdown. Asks for a
 * fresh code first (the dialog opens by itself). */
export function useDownloadExpenses() {
  return useMutation({
    mutationFn: async ({ month, format }: { month: string; format: MonthFormat }) =>
      saveDownload(await apiDownload(`/v1/expenses/export?month=${encodeURIComponent(month)}&format=${format}`)),
  });
}

export function useExpenses(f: ExpenseFilters) {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) if (v !== "" && v !== undefined) qs.set(k, String(v));
  return useQuery({
    queryKey: expenseKeys.list(f),
    queryFn: ({ signal }) => apiGet(`/v1/expenses?${qs}`, listSchema, signal),
    placeholderData: keepPreviousData,
  });
}

export function useExpense(id: string) {
  return useQuery({ queryKey: expenseKeys.detail(id), queryFn: ({ signal }) => apiGet(`/v1/expenses/${encodeURIComponent(id)}`, expenseSchema, signal) });
}

/** Adds an expense (no id) or saves over the version that was read. */
export function useSaveExpense() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: ExpenseInput & { id?: string }) =>
      id ? apiSend("PUT", `/v1/expenses/${encodeURIComponent(id)}`, body, expenseSchema) : apiSend("POST", "/v1/expenses", body, expenseSchema),
    // The partners changed since the form opened: read them again before the mutation settles, so Save stays on
    // "Saving" until the split shows the new shares and the next tap sends the new revision.
    onError: (e) => (e instanceof ApiError && e.code === "PARTNERS_CHANGED" ? qc.invalidateQueries({ queryKey: expenseKeys.lists() }) : undefined),
    onSuccess: (x) => {
      qc.setQueryData(expenseKeys.detail(x.id), x);
      void qc.invalidateQueries({ queryKey: expenseKeys.balances() });
      void qc.invalidateQueries({ queryKey: expenseKeys.credits() });
      // A vendor sheet shows what was spent with it (11a); the raw key, as vendors.ts imports this file.
      void qc.invalidateQueries({ queryKey: ["finance", "vendors", "detail"] });
      // A purchase order shows what was paid against it (12b2); the raw key, as purchase-orders.ts imports this file.
      void qc.invalidateQueries({ queryKey: ["finance", "purchase-orders"] });
      // Returned, so Save stays on Saving until the list shows the expense: the sheet never closes onto a list without it.
      return qc.invalidateQueries({ queryKey: expenseKeys.lists() });
    },
  });
}

/** Deletes an expense with the reason; it stays readable, out of the list and the sums. */
export function useDeleteExpense() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) => apiSend("POST", `/v1/expenses/${encodeURIComponent(id)}/delete`, { reason }, noContent),
    onSuccess: (_, { id }) => {
      void qc.invalidateQueries({ queryKey: expenseKeys.detail(id) });
      void qc.invalidateQueries({ queryKey: expenseKeys.lists() });
      void qc.invalidateQueries({ queryKey: expenseKeys.balances() });
      void qc.invalidateQueries({ queryKey: expenseKeys.credits() });
      // A vendor sheet shows what was spent with it (11a); the raw key, as vendors.ts imports this file.
      void qc.invalidateQueries({ queryKey: ["finance", "vendors", "detail"] });
      void qc.invalidateQueries({ queryKey: ["finance", "purchase-orders"] });
    },
  });
}

/** Sends one bill: announced, sent straight to storage, then checked by Mission Control. It waits for the save. */
export function useUploadBill() {
  return useMutation({
    mutationFn: async ({ file, signal }: { file: File; signal: AbortSignal }) => {
      const ticket = await apiSend("POST", "/v1/expenses/bills", { content_type: file.type, size_bytes: file.size }, uploadTicketSchema, { signal });
      await putFile({ url: ticket.upload_url, headers: ticket.headers, file, onProgress: () => {}, signal });
      // Reading a photo takes the server a moment longer than the usual call.
      return apiSend("POST", `/v1/expenses/bills/${encodeURIComponent(ticket.id)}/confirm`, { file_name: file.name }, waitingBillSchema, { signal, timeoutMs: 30_000 });
    },
  });
}

/** What Scan a bill (9e2) read from a photo; every field was checked on the server and is empty when it failed. */
export const readingSchema = z.object({
  vendor_name: z.string(),
  vendor_gstin: z.string(),
  bill_number: z.string(),
  bill_date: z.string(),
  total_paise: z.number(),
  taxable_paise: z.number(),
  cgst_paise: z.number(),
  sgst_paise: z.number(),
  igst_paise: z.number(),
  cess_paise: z.number(),
  category_id: z.string(),
});
export type BillReading = z.infer<typeof readingSchema>;

/** Reads the person's own waiting bill photo; nothing is saved. */
export function useReadBill() {
  return useMutation({
    mutationFn: ({ id, signal }: { id: string; signal: AbortSignal }) =>
      apiSend("POST", `/v1/expenses/bills/${encodeURIComponent(id)}/read`, {}, readingSchema, { signal, timeoutMs: 40_000 }),
  });
}

/** Where a saved bill opens: streamed through Mission Control behind sign in. */
export function billUrl(expenseId: string, billId: string): string {
  return apiUrl(`/v1/expenses/${encodeURIComponent(expenseId)}/bills/${encodeURIComponent(billId)}`);
}

/** Balances and settling up (Phase 9d): summed on every read, never stored. */
const balanceSchema = z.object({
  partner_id: z.string(),
  name: z.string(),
  active: z.boolean(),
  me: z.boolean(),
  paid_paise: z.number(),
  share_paise: z.number(),
  sent_paise: z.number(),
  received_paise: z.number(),
  net_paise: z.number(),
});
export type Balance = z.infer<typeof balanceSchema>;

const paymentSchema = z.object({ from_id: z.string(), from_name: z.string(), to_id: z.string(), to_name: z.string(), amount_paise: z.number() });
export type SuggestedPayment = z.infer<typeof paymentSchema>;

const settlementSchema = z.object({
  id: z.string(),
  status: z.enum(["recorded", "deleted"]),
  from_id: z.string(),
  from_name: z.string(),
  to_id: z.string(),
  to_name: z.string(),
  amount_paise: z.number(),
  paid_on: z.string(),
  payment_mode: z.string(),
  note: z.string(),
  created_by_name: z.string(),
  created_at: z.string(),
  deleted_by_name: z.string().optional(),
  delete_reason: z.string().optional(),
  can_delete: z.boolean(),
});
export type Settlement = z.infer<typeof settlementSchema>;

const standingSchema = z.object({
  balances: z.array(balanceSchema),
  payments: z.array(paymentSchema),
  settlements: z.array(settlementSchema),
  record_any: z.boolean(),
});
export type Standing = z.infer<typeof standingSchema>;

export type SettleInput = { from_id: string; to_id: string; amount_paise: number; paid_on: string; payment_mode: string; note: string };

export function useBalances(enabled = true) {
  return useQuery({ queryKey: expenseKeys.balances(), queryFn: ({ signal }) => apiGet("/v1/expenses/balances", standingSchema, signal), enabled });
}

/** Records a payment between partners; the balances are read again. */
export function useRecordSettlement() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: SettleInput) => apiSend("POST", "/v1/settlements", body, settlementSchema),
    onSuccess: () => void qc.invalidateQueries({ queryKey: expenseKeys.balances() }),
  });
}

/** Deletes a payment with a reason; it stays listed and leaves the balances. */
export function useDeleteSettlement() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) => apiSend("POST", `/v1/settlements/${encodeURIComponent(id)}/delete`, { reason }, noContent),
    onSuccess: () => void qc.invalidateQueries({ queryKey: expenseKeys.balances() }),
  });
}
