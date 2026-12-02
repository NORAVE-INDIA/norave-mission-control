"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

/** Delivery settings (S9c): the working days a Ready to ship piece takes to leave us, and the couriers. */

export const courierSchema = z.object({
  name: z.string(),
  track_url: z.string(),
});
export type Courier = z.infer<typeof courierSchema>;

export const deliverySchema = z.object({
  version: z.number(),
  ready_min_days: z.number(),
  ready_max_days: z.number(),
  road_days: z.number(),
  couriers: z.array(courierSchema),
  created_by_name: z.string(),
  created_at: z.string(),
  versions: z.array(
    z.object({
      version: z.number(),
      ready_min_days: z.number(),
      ready_max_days: z.number(),
      road_days: z.number(),
      couriers: z.number(),
      created_by_name: z.string(),
      created_at: z.string(),
    }),
  ),
});
export type Delivery = z.infer<typeof deliverySchema>;

export type DeliveryInput = {
  ready_min_days: number;
  ready_max_days: number;
  road_days: number;
  couriers: Courier[];
};

export const deliveryKeys = {
  all: ["delivery"] as const,
  detail: () => [...deliveryKeys.all, "detail"] as const,
};

export function useDelivery() {
  return useQuery({
    queryKey: deliveryKeys.detail(),
    queryFn: ({ signal }) => apiGet("/v1/delivery", deliverySchema, signal),
  });
}

export function useSaveDelivery() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: DeliveryInput) =>
      apiSend("PUT", "/v1/delivery", body, deliverySchema),
    onSuccess: (d) => qc.setQueryData(deliveryKeys.detail(), d),
  });
}

/** The window as shoppers read it at checkout, the same words the store builds. */
export function promiseOf(min: number, max: number): string {
  if (min === max)
    return max === 1
      ? "Leaves us in 1 working day"
      : `Leaves us in ${max} working days`;
  return `Leaves us in ${min} to ${max} working days`;
}
