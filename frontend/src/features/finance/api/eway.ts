"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

/** E-way bills (Phase 13e): the two limits on Seller details, and an order's e-way bill number. */

export const ewaySettingsSchema = z.object({
  between_paise: z.number(),
  within_paise: z.number(),
  version: z.number(),
  updated_by_name: z.string(),
  updated_at: z.string(),
  default_paise: z.number(),
  can_change: z.boolean(),
});
export type EwaySettings = z.infer<typeof ewaySettingsSchema>;

export const ewayBillSchema = z.object({ number: z.string(), entered_by_name: z.string(), entered_at: z.string().nullable() });
export type EwayBill = z.infer<typeof ewayBillSchema>;

export const ewayKeys = {
  all: ["finance", "eway"] as const,
  settings: () => [...ewayKeys.all, "settings"] as const,
};

export function useEwaySettings() {
  return useQuery({ queryKey: ewayKeys.settings(), queryFn: ({ signal }) => apiGet("/v1/finance/eway", ewaySettingsSchema, signal) });
}

export function useSaveEway() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { between_paise: number; within_paise: number; version: number }) => apiSend("PUT", "/v1/finance/eway", body, ewaySettingsSchema),
    onSuccess: (s) => {
      qc.setQueryData(ewayKeys.settings(), s);
      // Invoices, orders and purchase orders flag against the new limits.
      void qc.invalidateQueries({ queryKey: ["finance", "invoices"] });
      void qc.invalidateQueries({ queryKey: ["orders"] });
      void qc.invalidateQueries({ queryKey: ["finance", "purchase-orders"] });
    },
  });
}

/** Keeps the e-way bill number typed on the packing screen. */
export function useSetOrderEway(orderId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (number: string) => apiSend("PUT", `/v1/orders/${encodeURIComponent(orderId)}/eway`, { number }, ewayBillSchema),
    // Waits for the order to come back, so the new number shows at once, never the old one.
    onSuccess: () => qc.invalidateQueries({ queryKey: ["orders"] }),
  });
}
