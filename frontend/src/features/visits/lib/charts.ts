import type { HeatCell } from "../api/schemas";

/** Plain helpers for the visit charts: days as dates, short labels, shares for the donuts and the heatmap's shades. */

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** "2026-11-15" as the moment that IST day starts. */
export function dayDate(day: string): Date {
  return new Date(`${day}T00:00:00+05:30`);
}

/** "2026-11-15" as "15 Nov". */
export function dayLabel(day: string): string {
  const [, m, d] = day.split("-").map(Number);
  return m >= 1 && m <= 12 && d ? `${d} ${MONTHS[m - 1]}` : day;
}

/** A minute of the Live line as "7:21 PM" in IST. */
export function minuteLabel(at: string): string {
  return new Date(at).toLocaleTimeString("en-IN", { hour: "numeric", minute: "2-digit", hour12: true, timeZone: "Asia/Kolkata" }).toUpperCase();
}

export type Share = { key: string; label: string; value: number };

/**
 * The biggest groups for a donut: up to `keep` of them as they are, the rest folded into "Everything else", and
 * groups with nothing left out (a donut of zeros says nothing).
 */
export function topShares(rows: Share[], keep = 4): Share[] {
  const live = rows.filter((r) => r.value > 0).sort((a, b) => b.value - a.value);
  if (live.length <= keep + 1) return live;
  const rest = live.slice(keep).reduce((n, r) => n + r.value, 0);
  return [...live.slice(0, keep), { key: "rest", label: "Everything else", value: rest }];
}

/** A share as a whole percent of the total, "0%" when there is no total. */
export function percentOf(value: number, total: number): string {
  return total > 0 ? `${Math.round((value / total) * 100)}%` : "0%";
}

/** Shades for the donut slices, darkest first, from the chart tokens. */
export const SHARE_COLORS = ["var(--chart-1)", "var(--chart-2)", "var(--chart-3)", "var(--chart-4)", "var(--chart-5)"] as const;
/** The same shades as background classes, for the legend swatches. */
export const SHARE_SWATCHES = ["bg-chart-1", "bg-chart-2", "bg-chart-3", "bg-chart-4", "bg-chart-5"] as const;

/** The heatmap cells as 7 rows (Monday first) of 24 hours, whatever order or gaps the server sent. */
export function heatRows(cells: HeatCell[]): number[][] {
  const rows = Array.from({ length: 7 }, () => Array<number>(24).fill(0));
  for (const c of cells) {
    if (c.weekday >= 1 && c.weekday <= 7 && c.hour >= 0 && c.hour <= 23) rows[c.weekday - 1][c.hour] = c.visits;
  }
  return rows;
}

export type Busiest = { weekday: number; hour: number; visits: number };

/** The busiest day and hour, for the heatmap's one line summary, or null when nobody came. */
export function busiest(rows: number[][]): Busiest | null {
  let best: Busiest | null = null;
  for (let d = 0; d < rows.length; d++) {
    for (let h = 0; h < rows[d].length; h++) {
      const v = rows[d][h];
      if (v > 0 && (best === null || v > best.visits)) best = { weekday: d, hour: h, visits: v };
    }
  }
  return best;
}

/** The day in four parts, as the dashboard's Visits by time shows it: hours from (inclusive) to (exclusive), IST. */
export const DAYPARTS = [
  { name: "Night", hours: "12 AM to 8 AM", from: 0, to: 8 },
  { name: "Morning", hours: "8 AM to 12 PM", from: 8, to: 12 },
  { name: "Afternoon", hours: "12 PM to 4 PM", from: 12, to: 16 },
  { name: "Evening", hours: "4 PM to 12 AM", from: 16, to: 24 },
] as const;

/** The week's hours (7 rows, Monday first, of 24) folded into the four parts of the day: 4 rows of 7 days. */
export function daypartRows(rows: number[][]): number[][] {
  return DAYPARTS.map((p) => rows.map((hours) => hours.slice(p.from, p.to).reduce((a, b) => a + b, 0)));
}

/** The busiest part of the week (part 0 to 3, day 0 to 6, Monday first), or null when nobody came. */
export function busiestPart(parts: number[][]): { part: number; day: number; visits: number } | null {
  const best = busiest(parts);
  return best ? { part: best.weekday, day: best.hour, visits: best.visits } : null;
}
