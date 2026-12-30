import { ApiError, errorMessage } from "@/lib/api/client";

import type { FunnelStep, Visit } from "../api/schemas";

/** Plain words for visits: where from, place, device, length, the funnel shares and the date range in the address. */

export const SOURCES = [
  { value: "instagram", label: "Instagram" },
  { value: "whatsapp", label: "WhatsApp" },
  { value: "google", label: "Google" },
  { value: "bing", label: "Bing" },
  { value: "duckduckgo", label: "DuckDuckGo" },
  { value: "yahoo", label: "Yahoo" },
  { value: "ai", label: "AI assistants" },
  { value: "facebook", label: "Facebook" },
  { value: "pinterest", label: "Pinterest" },
  { value: "direct", label: "Typed address" },
  { value: "other", label: "Another site" },
] as const;

export const DEVICES = [
  { value: "phone", label: "Phone" },
  { value: "tablet", label: "Tablet" },
  { value: "computer", label: "Computer" },
] as const;

/** Which side of the store a visit opened (H7b). A visit to both is on the men's list and the women's list. */
export const SIDES = [
  { value: "men", label: "Men's side" },
  { value: "women", label: "Women's side" },
  { value: "both", label: "Both sides" },
  { value: "none", label: "Neither side" },
] as const;

/** What a visit did in the season (W6), as the server names it. */
export const DEEDS = [
  { value: "midnight_seen", label: "Saw midnight through" },
  { value: "midnight_skipped", label: "Ended midnight early" },
] as const;

function title(s: string): string {
  return s.charAt(0).toUpperCase() + s.slice(1);
}

export function sourceLabel(source: string): string {
  if (!source) return "Not known";
  return SOURCES.find((s) => s.value === source.toLowerCase())?.label ?? title(source.replace(/[_-]+/g, " "));
}

export function deviceLabel(device: string): string {
  if (!device) return "Not known";
  return DEVICES.find((d) => d.value === device.toLowerCase())?.label ?? title(device);
}

/** The side a visit opened in words; the server sends "" for neither. */
export function sideLabel(side: string): string {
  return SIDES.find((s) => s.value === (side || "none"))?.label ?? "Not known";
}

/** The visitors list of one side for the days, opened at the list itself. */
export function sideHref(range: Range, side: string): string {
  return `/visitors?${new URLSearchParams({ from: range.from, to: range.to, side })}#visits`;
}

/** "Mumbai, Maharashtra" style place, or a plain note when nothing is known. */
export function placeText(v: Pick<Visit, "city" | "region">): string {
  return [v.city, v.region].filter(Boolean).join(", ") || "Not known";
}

/** 40 seconds, 4 min, 1 hr 5 min. */
export function lengthText(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  if (s < 60) return s <= 1 ? "Just arrived" : `${s} sec`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  const rest = m % 60;
  return rest > 0 ? `${h} hr ${rest} min` : `${h} hr`;
}

export function pagesText(n: number): string {
  return `${n} ${n === 1 ? "page" : "pages"}`;
}

/** How many on the store now, in a sentence. */
export function nowText(n: number): string {
  if (n <= 0) return "Nobody is on the store right now.";
  return n === 1 ? "1 person is on the store." : `${n} people are on the store.`;
}

export type FunnelRow = { key: string; label: string; count: number; /** Width of the bar against the first step, 0 to 100. */ bar: number; /** Share of the step before that carried on, or null for the first step. When the step is bigger than the one before it (people open a product straight from Instagram, or join a list without a size) this is its share of all visits instead. */ kept: number | null; /** What `kept` is a share of. */ keptOf: "step" | "visits" };

/** The funnel bars and how much each step kept from the one before it. */
export function funnelRows(steps: readonly FunnelStep[]): FunnelRow[] {
  const first = steps[0]?.count ?? 0;
  return steps.map((s, i) => {
    const before = i === 0 ? 0 : steps[i - 1].count;
    // A step cannot carry on more than 100% of the one before it: say its share of all visits instead.
    const ofVisits = i > 0 && s.count > before;
    return {
      key: s.key,
      label: s.label,
      count: s.count,
      bar: first > 0 ? Math.min(100, Math.round((s.count / first) * 100)) : 0,
      kept: i === 0 ? null : ofVisits ? (first > 0 ? Math.min(100, Math.round((s.count / first) * 100)) : 0) : before > 0 ? Math.round((s.count / before) * 100) : 0,
      keptOf: ofVisits ? "visits" : "step",
    };
  });
}

/* Date range. Days are YYYY-MM-DD in IST. */

const DAY = /^\d{4}-\d{2}-\d{2}$/;
const dayFmt = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kolkata", year: "numeric", month: "2-digit", day: "2-digit" });

export function isDay(s: string | null | undefined): s is string {
  if (!s || !DAY.test(s)) return false;
  const d = new Date(`${s}T00:00:00Z`);
  return !Number.isNaN(d.getTime()) && d.toISOString().slice(0, 10) === s;
}

/** Today in IST as YYYY-MM-DD. */
export function todayIst(now: Date = new Date()): string {
  return dayFmt.format(now);
}

export function addDays(day: string, n: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

export type Range = { from: string; to: string };

export const RANGE_PRESETS = [
  { value: "today", label: "Today" },
  { value: "yesterday", label: "Yesterday" },
  { value: "7", label: "Last 7 days" },
  { value: "30", label: "Last 30 days" },
  { value: "custom", label: "Pick dates" },
] as const;

export function presetRange(preset: string, now: Date = new Date()): Range | null {
  const today = todayIst(now);
  switch (preset) {
    case "today":
      return { from: today, to: today };
    case "yesterday":
      return { from: addDays(today, -1), to: addDays(today, -1) };
    case "7":
      return { from: addDays(today, -6), to: today };
    case "30":
      return { from: addDays(today, -29), to: today };
    default:
      return null;
  }
}

/** The range from the address. Anything missing or not a real day falls back to the usual days (the last 7); to never comes before from. */
export function parseRange(params: URLSearchParams, now: Date = new Date(), usual: "7" | "30" = "7"): Range {
  const fallback = presetRange(usual, now) as Range;
  const from = params.get("from");
  const to = params.get("to");
  const a = isDay(from) ? from : null;
  const b = isDay(to) ? to : null;
  if (!a && !b) return fallback;
  const start = a ?? b ?? fallback.from;
  const end = b ?? a ?? fallback.to;
  return start <= end ? { from: start, to: end } : { from: end, to: start };
}

/** Which preset the range is, or "custom". */
export function presetOf(range: Range, now: Date = new Date()): string {
  for (const p of RANGE_PRESETS) {
    const r = presetRange(p.value, now);
    if (r && r.from === range.from && r.to === range.to) return p.value;
  }
  return "custom";
}

/** A choice that is one of the allowed values, otherwise empty. */
export function pickOf(value: string | null, allowed: readonly { value: string }[]): string {
  return allowed.some((a) => a.value === value) ? (value ?? "") : "";
}

/** The query string for the visits list. */
export function visitsQuery(f: { from: string; to: string; source: string; device: string; side?: string; did?: string; page: number; size: number }): string {
  const q = new URLSearchParams({ from: f.from, to: f.to, page: String(f.page), size: String(f.size) });
  if (f.source) q.set("source", f.source);
  if (f.device) q.set("device", f.device);
  if (f.side) q.set("side", f.side);
  if (f.did) q.set("did", f.did);
  return q.toString();
}

/** The server's own words for a refused range ("Choose 6 months or less."), else the plain error message. */
export function rangeError(e: unknown): string {
  if (e instanceof ApiError && e.fields) {
    const f = e.fields.to ?? e.fields.from ?? e.fields.by;
    if (f) return f;
  }
  return errorMessage(e);
}
