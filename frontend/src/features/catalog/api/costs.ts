"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

/**
 * Purchase cost per size (Phase 11b): what one piece of a size costs to buy, the vendor and from which day, as a history
 * like prices. Only owners, admins and finance read it, from its own address; the product itself never carries a cost.
 */

const costRowSchema = z.object({
  id: z.string(),
  variant_id: z.string(),
  cost_paise: z.number(),
  vendor_id: z.string(),
  vendor_name: z.string(),
  starts_on: z.string(),
  /** Empty while it is the cost now. */
  ends_on: z.string(),
  note: z.string(),
  created_by_name: z.string(),
  created_at: z.string(),
  /** Set when another cost with the same first day took its place. */
  replaced_at: z.string().nullable(),
});
export type CostRow = z.infer<typeof costRowSchema>;

const costsSchema = z.object({
  items: z.array(costRowSchema),
  vendors: z.array(z.object({ id: z.string(), name: z.string() })),
  can_manage: z.boolean(),
});
export type Costs = z.infer<typeof costsSchema>;

export type CostBody = { variant_ids: string[]; cost_paise: number; vendor_id: string; starts_on: string; note: string };

export const costKeys = {
  all: ["catalog", "costs"] as const,
  product: (id: string) => [...costKeys.all, id] as const,
};

/** The cost in force for a size: not ended and not replaced. */
export function currentCost(rows: readonly CostRow[], variantId: string): CostRow | undefined {
  return rows.find((r) => r.variant_id === variantId && r.ends_on === "" && r.replaced_at === null);
}

export function useProductCosts(productId: string) {
  return useQuery({ queryKey: costKeys.product(productId), queryFn: ({ signal }) => apiGet(`/v1/products/${encodeURIComponent(productId)}/costs`, costsSchema, signal) });
}

/** Saves a cost and keeps the answer (every row again) as the product's costs. */
export function useSetCost(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CostBody) => apiSend("POST", `/v1/products/${encodeURIComponent(productId)}/costs`, body, costsSchema),
    onSuccess: (out) => qc.setQueryData(costKeys.product(productId), out),
    // A refused save (someone saved at the same moment, a day already taken) reads the costs again, so reopening shows theirs.
    onError: () => qc.invalidateQueries({ queryKey: costKeys.product(productId) }),
  });
}
