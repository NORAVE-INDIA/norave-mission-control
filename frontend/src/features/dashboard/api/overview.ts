"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet } from "@/lib/api/client";

export const overviewSchema = z.object({
  from: z.string(),
  to: z.string(),
  orders: z
    .object({
      paid: z.number(),
      pieces: z.number(),
      /** What shoppers paid at checkout in the range, before refunds (D3); null for people who may not see money. */
      paid_paise: z.number().nullable().default(null),
      // How many real orders paid_paise came from (money roles only), for the average order.
      money_orders: z.number().nullable().default(null),
      states: z.array(z.object({ code: z.string(), name: z.string(), orders: z.number() })),
    })
    .nullable(),
  money: z
    .object({
      sales_paise: z.number(),
      cm1_paise: z.number(),
      cm2_paise: z.number(),
      cm2_sales_paise: z.number(),
      fee_unknown: z.number(),
      unknown_cost: z.number(),
      lines: z.number(),
      days: z.array(z.object({ day: z.string(), sales_paise: z.number(), cm1_paise: z.number() })),
      products: z.array(z.object({ id: z.string(), name: z.string(), sales_paise: z.number(), cm1_paise: z.number() })),
    })
    .nullable(),
});
export type Overview = z.infer<typeof overviewSchema>;

/** The dashboard's overview for a range of days (13d): each part only for the roles that may see it. */
export function useOverview(from: string, to: string) {
  return useQuery({
    queryKey: ["dashboard", "overview", from, to] as const,
    queryFn: ({ signal }) => apiGet(`/v1/dashboard/overview?from=${from}&to=${to}`, overviewSchema, signal),
    placeholderData: keepPreviousData,
  });
}
