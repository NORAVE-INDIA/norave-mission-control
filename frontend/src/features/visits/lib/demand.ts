import type { DemandProduct } from "../api/schemas";
import { addDays, todayIst, type Range } from "./visits";

/** Plain words and rules for the Demand board: range pills, ranking, time, selling state and the small number rule. */

export const DEMAND_RANGES = [
  { value: "today", label: "Today", days: 1 },
  { value: "7", label: "7 days", days: 7 },
  { value: "30", label: "30 days", days: 30 },
  { value: "90", label: "90 days", days: 90 },
] as const;

/** The range a pill stands for, ending today in IST. */
export function pillRange(days: number, now: Date = new Date()): Range {
  const today = todayIst(now);
  return { from: addDays(today, -(days - 1)), to: today };
}

/** Which pill the range is, or "" when it is some other set of days. */
export function pillOf(range: Range, now: Date = new Date()): string {
  return DEMAND_RANGES.find((p) => {
    const r = pillRange(p.days, now);
    return r.from === range.from && r.to === range.to;
  })?.value ?? "";
}

export const RANK_BY = [
  { value: "visits", label: "Visits" },
  { value: "seconds", label: "Time" },
  { value: "sizes", label: "Sizes" },
  { value: "joins", label: "Joins" },
] as const;
export type RankBy = (typeof RANK_BY)[number]["value"];

export function isRankBy(v: string | null): v is RankBy {
  return RANK_BY.some((r) => r.value === v);
}

/** Every product, most first by the chosen number, then by visits, then by name. Zero stays in the list. */
export function rankProducts(products: readonly DemandProduct[], by: RankBy): DemandProduct[] {
  return [...products].sort((a, b) => b[by] - a[by] || b.visits - a.visits || a.name.localeCompare(b.name));
}

/** Average seconds as "1m 20s" or "45s". Nothing to average shows "0s". */
export function secondsText(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  const rest = s % 60;
  return rest > 0 ? `${m}m ${rest}s` : `${m}m`;
}

const SELL_STATES: Record<string, string> = { notify: "Notify me", preorder: "Pre-order", ready: "Ready to ship" };

export function sellStateLabel(state: string): string {
  return SELL_STATES[state] ?? "Not known";
}

/** Fewer visits than the server's threshold is too few to say anything. */
export function isThin(visits: number, threshold: number): boolean {
  return visits < threshold;
}

export function thinNote(threshold: number): string {
  return `Fewer than ${threshold} visits. Too few to say yet.`;
}

export function countText(n: number): string {
  return n.toLocaleString("en-IN");
}

/** A count with its word: "1 visit", "2 visits", "1,204 joins". */
export function countOf(n: number, one: string, many: string): string {
  return `${countText(n)} ${n === 1 ? one : many}`;
}

/** The option line: "Size M" or "Colour Tan". */
export function optionText(kind: string, value: string): string {
  return `${kind === "colour" ? "Colour" : "Size"} ${value}`;
}

export const AUDIENCE_BY = [
  { value: "source", label: "Source" },
  { value: "campaign", label: "Campaign" },
  { value: "city", label: "City" },
  { value: "device", label: "Device" },
  { value: "hour", label: "Hour" },
  { value: "weekday", label: "Day" },
] as const;
export type AudienceBy = (typeof AUDIENCE_BY)[number]["value"];

export function isAudienceBy(v: string | null): v is AudienceBy {
  return AUDIENCE_BY.some((a) => a.value === v);
}

const HOUR_LABEL = /^(\d{1,2})\s*(am|pm)$/i;

/** "7 PM" from the server's label when it already reads that way, otherwise built from the hour key (0 to 23). */
export function hourText(key: string, label: string): string {
  const m = HOUR_LABEL.exec(label.trim());
  if (m) return `${Number(m[1])} ${m[2].toUpperCase()}`;
  const h = Number(key);
  if (!Number.isInteger(h) || h < 0 || h > 23) return label;
  return `${h % 12 === 0 ? 12 : h % 12} ${h < 12 ? "AM" : "PM"}`;
}

/** What to say when a split has no rows. */
export function audienceEmptyText(by: string): string {
  if (by === "city") return "City and state show once the store runs behind Cloudflare.";
  return "Nobody visited in these days.";
}
