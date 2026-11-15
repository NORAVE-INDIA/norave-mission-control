import { addDays, todayIst } from "@/features/visits/lib/visits";
import { formatDateIst } from "@/lib/format";

import type { Join, ListRow } from "../api/schemas";

/** Plain words and address parts for people and lists. */

export const DAY_CHOICES = [
  { value: "", label: "Any day" },
  { value: "today", label: "Today" },
  { value: "7", label: "Last 7 days" },
  { value: "30", label: "Last 30 days" },
] as const;

/** The days chosen in the address as a range, or null for any day. */
export function daysRange(choice: string | null, now: Date = new Date()): { from: string; to: string } | null {
  const today = todayIst(now);
  if (choice === "today") return { from: today, to: today };
  if (choice === "7") return { from: addDays(today, -6), to: today };
  if (choice === "30") return { from: addDays(today, -29), to: today };
  return null;
}

/** The value of a list in the address and the menu: product:<id> or collection:<id>. */
export function listValue(l: Pick<ListRow | Join, "kind" | "id">): string {
  return `${l.kind}:${l.id}`;
}

/** The query string for the people list. */
export function peopleQuery(f: { q: string; list: string; days: string; page: number; size: number }, now: Date = new Date()): string {
  const q = new URLSearchParams({ page: String(f.page), size: String(f.size) });
  if (f.q.trim()) q.set("q", f.q.trim());
  if (f.list) q.set("list", f.list);
  const r = daysRange(f.days, now);
  if (r) {
    q.set("from", r.from);
    q.set("to", r.to);
  }
  return q.toString();
}

/** Who a person is on screen: their number, else their email. */
export function whoText(p: { phone: string; email: string }): string {
  return p.phone || p.email || "No details";
}

/** The kind of list in a word. */
export function kindLabel(kind: "product" | "collection"): string {
  return kind === "collection" ? "Collection" : "Product";
}

/** "Told 12 Nov 2026" or "Not told yet". */
export function toldText(told: string | null): string {
  return told ? `Told ${formatDateIst(new Date(told))}` : "Not told yet";
}

/** How many on a list are not told yet, in a sentence. */
export function untoldText(n: number): string {
  if (n <= 0) return "Everyone is told";
  return n === 1 ? "1 person not told yet" : `${n} people not told yet`;
}

/** The joins-per-day bar widths against the busiest day, 0 to 100. */
export function barWidths(days: readonly { joins: number }[]): number[] {
  const top = Math.max(0, ...days.map((d) => d.joins));
  return days.map((d) => (top > 0 ? Math.round((d.joins / top) * 100) : 0));
}

/** The confirmation after marking a list as told. */
export function markedText(n: number): string {
  if (n <= 0) return "Nobody was left to mark as told.";
  return n === 1 ? "1 person marked as told." : `${n} people marked as told.`;
}

/** The confirmation after removing a person. */
export const REMOVED_TEXT = "Removed from the list of people.";
