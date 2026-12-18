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
  courier_min_days: z.number(),
  courier_max_days: z.number(),
  couriers: z.array(courierSchema),
  created_by_name: z.string(),
  created_at: z.string(),
  versions: z.array(
    z.object({
      version: z.number(),
      ready_min_days: z.number(),
      ready_max_days: z.number(),
      road_days: z.number(),
      courier_min_days: z.number(),
      courier_max_days: z.number(),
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
  courier_min_days: number;
  courier_max_days: number;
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

const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** The day n working days (Monday to Saturday) after now's day in IST, counted like the store's checkout. */
function workdaysAfter(now: Date, n: number): Date {
  const ist = new Date(now.getTime() + 330 * 60_000);
  const d = new Date(Date.UTC(ist.getUTCFullYear(), ist.getUTCMonth(), ist.getUTCDate()));
  for (let i = 0; i < n; ) {
    d.setUTCDate(d.getUTCDate() + 1);
    if (d.getUTCDay() !== 0) i++;
  }
  return d;
}

/**
 * When a Ready to ship piece bought at now arrives, as the store's product page writes the two days ("Tue 22 Dec"):
 * the soonest it leaves plus the courier's quickest, to the last day it may leave plus the courier's slowest (19f3).
 */
export function arrivalOf(now: Date, ready: [number, number], courier: [number, number]): [string, string] {
  const words = (d: Date) => `${WEEKDAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
  return [words(workdaysAfter(now, ready[0] + courier[0])), words(workdaysAfter(now, ready[1] + courier[1]))];
}
