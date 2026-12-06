"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { uploadTicketSchema } from "@/features/media/api/schemas";
import { putFile } from "@/features/media/lib/put-file";
import { apiGet, apiSend, apiUrl } from "@/lib/api/client";

import { expenseKeys } from "./expenses";

/** Vendors (Phase 11a): the people and companies NORAVÉ buys from or pays, switched off and never removed. */

/** A maker's BIS line (12d): valid or ending (until is the last day in force), ended, or none on record. */
export const bisSchema = z.object({ state: z.enum(["none", "valid", "ending", "ended"]), until: z.string() });
export type BIS = z.infer<typeof bisSchema>;

const licenceSchema = z.object({
  id: z.string(),
  number: z.string(),
  standard: z.string(),
  covers: z.string(),
  valid_from: z.string(),
  valid_until: z.string(),
  state: z.enum(["not_yet", "valid", "ending", "ended"]),
  file_kind: z.string(),
  file_name: z.string(),
  version: z.number(),
  created_by_name: z.string(),
  created_at: z.string(),
  updated_by_name: z.string(),
  updated_at: z.string(),
});
export type Licence = z.infer<typeof licenceSchema>;

/** The BIS line is null for someone who does not see purchase orders. */
const lineSchema = z.object({ id: z.string(), name: z.string(), gstin: z.string(), makes: z.string(), phone: z.string(), active: z.boolean(), bis: bisSchema.nullable() });
export type VendorLine = z.infer<typeof lineSchema>;

const listSchema = z.object({ items: z.array(lineSchema), total: z.number() });
export type VendorList = z.infer<typeof listSchema>;

const spendSchema = z.object({
  total_paise: z.number(),
  expenses: z.number(),
  recent: z.array(z.object({ id: z.string(), expense_date: z.string(), total_paise: z.number(), category_name: z.string(), description: z.string() })),
});

export const vendorSchema = z.object({
  id: z.string(),
  name: z.string(),
  gstin: z.string(),
  makes: z.string(),
  phone: z.string(),
  email: z.string(),
  notes: z.string(),
  active: z.boolean(),
  lead_id: z.string(),
  lead_name: z.string(),
  version: z.number(),
  created_by_name: z.string(),
  created_at: z.string(),
  updated_by_name: z.string(),
  updated_at: z.string(),
  /** Null for someone who does not see expenses. */
  spend: spendSchema.nullable(),
  /** Its purchase orders, newest first (Phase 12a); null for someone who does not see purchase orders. */
  purchase_orders: z.array(z.object({ id: z.string(), number: z.string(), state: z.string(), expected_on: z.string(), pieces: z.number() })).nullable(),
  can_change: z.boolean(),
  /** Its BIS licences and BIS line (12d); null for someone who does not see purchase orders. */
  licences: z.array(licenceSchema).nullable(),
  bis: bisSchema.nullable(),
  can_change_licences: z.boolean(),
});
export type Vendor = z.infer<typeof vendorSchema>;

export type VendorInput = { version: number; name: string; gstin: string; makes: string; phone: string; email: string; notes: string; active?: boolean };
export type VendorFilters = { q: string; active: string; page: number; size: number };

export const vendorKeys = {
  all: ["finance", "vendors"] as const,
  lists: () => [...vendorKeys.all, "list"] as const,
  list: (f: VendorFilters) => [...vendorKeys.lists(), f] as const,
  details: () => [...vendorKeys.all, "detail"] as const,
  detail: (id: string) => [...vendorKeys.details(), id] as const,
};

export function useVendors(f: VendorFilters) {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) if (v !== "" && v !== undefined) qs.set(k, String(v));
  return useQuery({ queryKey: vendorKeys.list(f), queryFn: ({ signal }) => apiGet(`/v1/vendors?${qs}`, listSchema, signal), placeholderData: keepPreviousData });
}

export function useVendor(id: string) {
  return useQuery({ queryKey: vendorKeys.detail(id), queryFn: ({ signal }) => apiGet(`/v1/vendors/${encodeURIComponent(id)}`, vendorSchema, signal) });
}

/** A saved vendor shows at once in its sheet, the list and the expense form's picks. */
function useSaved() {
  const qc = useQueryClient();
  return (v: Vendor) => {
    qc.setQueryData(vendorKeys.detail(v.id), v);
    void qc.invalidateQueries({ queryKey: expenseKeys.lists() });
    // Returned, so Save stays on Saving until the list shows the vendor.
    return qc.invalidateQueries({ queryKey: vendorKeys.lists() });
  };
}

/** Adds a vendor (no id) or saves over the version that was read. */
export function useSaveVendor() {
  const saved = useSaved();
  return useMutation({
    mutationFn: ({ id, ...body }: VendorInput & { id?: string }) =>
      id ? apiSend("PUT", `/v1/vendors/${encodeURIComponent(id)}`, body, vendorSchema) : apiSend("POST", "/v1/vendors", body, vendorSchema),
    onSuccess: saved,
  });
}

/** Makes a vendor from a lead, or answers the one already made from it. */
export function useVendorFromLead() {
  const saved = useSaved();
  return useMutation({
    mutationFn: (leadId: string) => apiSend("POST", `/v1/vendors/from-lead/${encodeURIComponent(leadId)}`, {}, vendorSchema),
    onSuccess: saved,
  });
}

export type LicenceInput = { version: number; number: string; standard: string; covers: string; valid_from: string; valid_until: string; remove_file?: boolean };

/**
 * Adds a licence (no licence id) or saves over the version read (12d). A new file is sent straight to storage first;
 * Mission Control checks and keeps it with the save.
 */
export function useSaveLicence() {
  const saved = useSaved();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ vendorId, licenceId, input, file }: { vendorId: string; licenceId?: string; input: LicenceInput; file?: File | null }) => {
      const body: LicenceInput & { file_token?: string; file_name?: string } = { ...input };
      if (file) {
        const ticket = await apiSend("POST", "/v1/vendors/licence-files", { content_type: file.type, size_bytes: file.size }, uploadTicketSchema);
        await putFile({ url: ticket.upload_url, headers: ticket.headers, file, onProgress: () => {}, signal: new AbortController().signal });
        body.file_token = ticket.id;
        body.file_name = file.name;
      }
      const base = `/v1/vendors/${encodeURIComponent(vendorId)}/licences`;
      // Reading a photo takes the server a moment longer than the usual call.
      return licenceId
        ? apiSend("PUT", `${base}/${encodeURIComponent(licenceId)}`, body, vendorSchema, { timeoutMs: 30_000 })
        : apiSend("POST", base, body, vendorSchema, { timeoutMs: 30_000 });
    },
    onSuccess: saved,
    // A refusal (someone changed it since) reads the vendor again, so the next try starts from what is there now.
    onError: (_e, { vendorId }) => qc.invalidateQueries({ queryKey: vendorKeys.detail(vendorId) }),
  });
}

/** Marks a licence removed at the version read; it stays in the record. */
export function useRemoveLicence() {
  const saved = useSaved();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ vendorId, licenceId, version }: { vendorId: string; licenceId: string; version: number }) =>
      apiSend("POST", `/v1/vendors/${encodeURIComponent(vendorId)}/licences/${encodeURIComponent(licenceId)}/remove`, { version }, vendorSchema),
    onSuccess: saved,
    onError: (_e, { vendorId }) => qc.invalidateQueries({ queryKey: vendorKeys.detail(vendorId) }),
  });
}

/** Where a licence's file opens: streamed through Mission Control behind sign in. */
export function licenceFileUrl(vendorId: string, licenceId: string): string {
  return apiUrl(`/v1/vendors/${encodeURIComponent(vendorId)}/licences/${encodeURIComponent(licenceId)}/file`);
}
