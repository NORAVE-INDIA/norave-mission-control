import type { DemandProduct } from "../api/schemas";
import { addDays, todayIst, type Range } from "./visits";

/** Plain words and rules for the Demand board: range pills, ranking, time, selling state and the small number rule. */

export const DEMAND_RANGES = [
  { value: "today", label: "Today", days: 1 },
  { value: "7", label: "Week", days: 7 },
  { value: "30", label: "Month", days: 30 },
  // Six months, the longest the store keeps each visit's steps (the server allows 186 days).
  { value: "183", label: "6 months", days: 183 },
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

/** Every product, most first by the chosen number, then by visits, then by name. Zero stays in the list. */
export function rankProducts(products: readonly DemandProduct[], by: RankBy): DemandProduct[] {
  return [...products].sort((a, b) => b[by] - a[by] || b.visits - a.visits || a.name.localeCompare(b.name));
}

/** The number a ranked row shows on its right: the one it is ranked by, in short words. */
export function rankDisplay(p: DemandProduct, by: RankBy): string {
  if (by === "seconds") return secondsText(p.seconds);
  if (by === "sizes") return countOf(p.sizes, "size", "sizes");
  if (by === "joins") return countOf(p.joins, "join", "joins");
  return countText(p.visits);
}

/** The steps a product's bar shows, from opening it to paying. */
export const PRODUCT_STEPS = [
  { key: "visits", label: "Opened" },
  { key: "sizes", label: "Picked a size" },
  { key: "wanted", label: "Added to bag or list" },
  { key: "paid", label: "Paid" },
] as const;

/** A product's numbers for PRODUCT_STEPS. A list join and a bag add both mean they wanted it. */
export function productSteps(p: DemandProduct): number[] {
  return [p.visits, p.sizes, p.bag_adds + p.joins, p.paid];
}

/** The steps a collection's bar shows. */
export const COLLECTION_STEPS = [
  { key: "visits", label: "Opened" },
  { key: "product_visits", label: "Went on to a piece" },
  { key: "joins", label: "Joined a list" },
] as const;

/** Rows a ranked panel shows at a time on the Demand board, so the page stays short. */
export const PANEL_PAGE = 8;

/** The rows of one page, counted from 1. */
export function pageRows<T>(rows: readonly T[], page: number, size: number = PANEL_PAGE): T[] {
  return rows.slice((page - 1) * size, page * size);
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
