// Ranges and words for the Margin page (Phase 13b). No React.

import type { Totals } from "../api/margin";

export const RANGES = ["month", "last_month", "30", "90", "365"] as const;
export type RangeKey = (typeof RANGES)[number];

export const RANGE_WORDS: Record<RangeKey, string> = { month: "This month", last_month: "Last month", "30": "30 days", "90": "90 days", "365": "12 months" };

const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

/** The days a range covers, today included, read on the person's own calendar day (IST for the team). */
export function rangeDays(key: RangeKey, now: Date): { from: string; to: string } {
  const y = now.getFullYear();
  const m = now.getMonth();
  if (key === "last_month") return { from: iso(new Date(y, m - 1, 1)), to: iso(new Date(y, m, 0)) };
  if (key === "month") return { from: iso(new Date(y, m, 1)), to: iso(now) };
  const days = Number(key);
  return { from: iso(new Date(y, m, now.getDate() - days + 1)), to: iso(now) };
}

/** Margin as a share of what was sold (after credit notes), "32%"; "No sales" when nothing was sold. */
export function percent(part: number, of: number): string {
  if (of <= 0) return "No sales";
  return `${Math.round((part / of) * 100)}%`;
}

/** The sales the CM1 share is taken of: sales less credit notes. */
export function netSales(t: Totals): number {
  return t.sales_paise - t.credit_paise;
}

/** The address of Margin narrowed to one order, product or batch over 12 months, for their own pages to link to. */
export function marginHref(only: { order?: string; product?: string; batch?: string }, by: "orders" | "sizes" | "batches" = "orders"): string {
  const q = new URLSearchParams({ range: "365" });
  if (by !== "orders") q.set("by", by);
  for (const [k, v] of Object.entries(only)) if (v) q.set(k, v);
  return `/margin?${q.toString()}`;
}
