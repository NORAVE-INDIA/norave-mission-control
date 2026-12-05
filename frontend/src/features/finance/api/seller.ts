"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend, apiUrl } from "@/lib/api/client";

/** Seller details on invoices (S6c): who NORAVE is on paper, its logo, signature and invoice series. */

export const signatureSchema = z.object({ id: z.string(), width: z.number(), height: z.number(), method: z.string() });
export type SignatureInfo = z.infer<typeof signatureSchema>;

export const profileSchema = z.object({
  id: z.string(),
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
  logo_asset_id: z.string().nullable(),
  logo_url: z.string().nullable(),
  signature: signatureSchema.nullable(),
  signatory_name: z.string(),
  signatory_title: z.string(),
  series_prefix: z.string(),
  terms: z.string(),
  footer: z.string(),
  created_by_name: z.string(),
  created_at: z.string(),
});
export type SellerProfile = z.infer<typeof profileSchema>;

export const sellerSchema = z.object({
  profile: profileSchema.nullable(),
  fy: z.string(),
  next_number: z.string(),
  states: z.array(z.object({ code: z.string(), name: z.string() })),
  versions: z.array(
    z.object({
      version: z.number(),
      trade_name: z.string(),
      gstin: z.string(),
      series_prefix: z.string(),
      has_signature: z.boolean(),
      created_by_name: z.string(),
      created_at: z.string(),
    }),
  ),
  /** The words Restore default puts back (Phase D). Absent from an older server: no Restore then. */
  defaults: z.object({ terms: z.string(), footer: z.string(), signatory_title: z.string() }).optional(),
});
export type Seller = z.infer<typeof sellerSchema>;

export type SellerInput = {
  legal_name: string;
  trade_name: string;
  gstin: string;
  address_line1: string;
  address_line2: string;
  city: string;
  pincode: string;
  email: string;
  phone: string;
  logo_asset_id: string | null;
  signature_id: string | null;
  signatory_name: string;
  signatory_title: string;
  series_prefix: string;
  terms: string;
  footer: string;
};

export const sellerKeys = {
  all: ["finance", "seller"] as const,
  detail: () => [...sellerKeys.all, "detail"] as const,
};

/** Where a signature picture is served from, behind login. */
export function signatureSrc(id: string): string {
  return apiUrl(`/v1/finance/seller/signatures/${encodeURIComponent(id)}`);
}

export function useSeller() {
  return useQuery({ queryKey: sellerKeys.detail(), queryFn: ({ signal }) => apiGet("/v1/finance/seller", sellerSchema, signal) });
}

/** Saves a new version. Asks for a fresh 2FA code first when the last one is older than five minutes. */
export function useSaveSeller() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: SellerInput) => apiSend("PUT", "/v1/finance/seller", body, sellerSchema),
    onSuccess: (seller) => qc.setQueryData(sellerKeys.detail(), seller),
  });
}

/** Sends a signature picture (drawn, typed or uploaded) to be cleaned and kept. */
export function useAddSignature() {
  return useMutation({
    mutationFn: ({ file, method }: { file: Blob; method: "drawn" | "typed" | "uploaded" }) => {
      const form = new FormData();
      form.append("method", method);
      form.append("file", file, "signature.png");
      return apiSend("POST", "/v1/finance/seller/signatures", form, signatureSchema, { timeoutMs: 30_000 });
    },
  });
}
