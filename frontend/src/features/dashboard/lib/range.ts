"use client";

import { useState } from "react";

import { useListParams } from "@/features/amazon/lib/use-list-params";

/** The dashboard's one range (D3): every card under These days reads it from the address. */
export const RANGES = [
  { value: "today", label: "Today" },
  { value: "7", label: "7 days" },
  { value: "30", label: "30 days" },
  { value: "month", label: "This month" },
  { value: "last_month", label: "Last month" },
] as const;
export type RangeKey = (typeof RANGES)[number]["value"];

const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

/** The days a dashboard range covers, today included. */
export function overviewDays(key: RangeKey, now: Date): { from: string; to: string } {
  const y = now.getFullYear();
  const m = now.getMonth();
  if (key === "today") return { from: iso(now), to: iso(now) };
  if (key === "month") return { from: iso(new Date(y, m, 1)), to: iso(now) };
  if (key === "last_month") return { from: iso(new Date(y, m - 1, 1)), to: iso(new Date(y, m, 0)) };
  return { from: iso(new Date(y, m, now.getDate() - Number(key) + 1)), to: iso(now) };
}

/** The Margin page's range for a dashboard range: the same days, or Margin's shortest (30 days) for Today and 7 days. */
export const marginRange = (r: RangeKey) => (r === "today" || r === "7" ? "30" : r);

/** The range in the address (This month when none), its days, and how to change it. */
export function useDashboardRange() {
  const { params, go } = useListParams();
  const raw = params.get("range");
  const range: RangeKey = RANGES.some((r) => r.value === raw) ? (raw as RangeKey) : "month";
  const [now] = useState(() => new Date());
  return { range, ...overviewDays(range, now), setRange: (v: string) => go({ range: v === "month" ? "" : v }) };
}
