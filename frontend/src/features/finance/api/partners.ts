"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { authKeys } from "@/features/auth/api/keys";
import { ApiError, apiGet, apiSend } from "@/lib/api/client";

import { expenseKeys } from "./expenses";

/** Partners (Phase 9a): who shares the company's costs, and their shares in basis points (10,000 is 100 percent). */

export const partnerSchema = z.object({
  id: z.string(),
  staff_id: z.string(),
  name: z.string(),
  share_bp: z.number(),
  active: z.boolean(),
  joined_at: z.string(),
  left_at: z.string().nullable(),
  role: z.string(),
  status: z.string(),
});
export type Partner = z.infer<typeof partnerSchema>;

export const partnerSetSchema = z.object({
  revision: z.number(),
  equal: z.boolean(),
  partners: z.array(partnerSchema),
  past: z.array(partnerSchema),
  // The team to choose from, only for the owner.
  people: z.array(z.object({ id: z.string(), name: z.string(), role: z.string(), status: z.string() })).optional(),
});
export type PartnerSet = z.infer<typeof partnerSetSchema>;

export type PartnersInput = { revision: number; equal: boolean; partners: { staff_id: string; share_bp: number }[] };

const KEY = ["partners"] as const;

export function usePartners() {
  return useQuery({ queryKey: KEY, queryFn: ({ signal }) => apiGet("/v1/partners", partnerSetSchema, signal) });
}

/** Saves every partner and share at once (the owner, with a fresh code: the dialog opens by itself). */
export function useSavePartners() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: PartnersInput) => apiSend("PUT", "/v1/partners", body, partnerSetSchema),
    // Someone changed the partners since the page opened: it reads them again, so it shows their change.
    onError: (e) => {
      if (e instanceof ApiError && e.code === "STALE_VERSION") void qc.invalidateQueries({ queryKey: KEY });
    },
    onSuccess: (set) => {
      qc.setQueryData(KEY, set);
      // Being a partner changes what a person may open: their session is read again. Who the partners are changes
      // the expenses' forms and the balances too.
      void qc.invalidateQueries({ queryKey: authKeys.session() });
      void qc.invalidateQueries({ queryKey: expenseKeys.all });
    },
  });
}

/** A share in basis points as people read it: "33.34%", "50%". */
export function shareWords(bp: number): string {
  // 1050 is "10.5%", never "10.50%"; 3334 is "33.34%".
  return `${Number.parseFloat((bp / 100).toFixed(2))}%`;
}

/** Equal shares for n partners in basis points, as the server works them out (the first takes the odd one). */
export function equalShares(n: number): number[] {
  return Array.from({ length: n }, (_, i) => Math.floor(10000 / n) + (i < 10000 % n ? 1 : 0));
}
