/** A date and a 12 hour time split into the pieces people pick, in the browser's own time zone. */

export type Meridiem = "AM" | "PM";
export type DateTimeParts = { date: string; hour: number; minute: number; meridiem: Meridiem };

/** 9:00 AM, the time offered before a person picks one. */
export const DEFAULT_PARTS: DateTimeParts = { date: "", hour: 9, minute: 0, meridiem: "AM" };

const pad = (n: number) => String(n).padStart(2, "0");

/** Splits a timestamp into local date (2026-11-12), hour 1 to 12, minute and AM or PM. Empty or bad text gives the default. */
export function partsFromIso(iso: string): DateTimeParts {
  const d = new Date(iso);
  if (!iso || Number.isNaN(d.getTime())) return DEFAULT_PARTS;
  const h = d.getHours();
  return { date: `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`, hour: h % 12 === 0 ? 12 : h % 12, minute: d.getMinutes(), meridiem: h >= 12 ? "PM" : "AM" };
}

/** The timestamp (UTC text) for the pieces, or "" when there is no date yet. */
export function isoFromParts(p: DateTimeParts): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(p.date);
  if (!m) return "";
  const h24 = (p.hour % 12) + (p.meridiem === "PM" ? 12 : 0);
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]), h24, p.minute, 0, 0);
  return Number.isNaN(d.getTime()) ? "" : d.toISOString();
}

/** Today as 2026-11-12 in the browser's time zone, for the earliest date a picker offers. */
export function todayLocal(now: Date = new Date()): string {
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}
