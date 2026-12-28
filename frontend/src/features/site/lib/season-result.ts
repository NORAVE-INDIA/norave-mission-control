import type { SeasonDays } from "@/features/visits/api/schemas";
import { dayLabel } from "@/features/visits/lib/charts";

/** The words of "What it did" (W6): a look's days beside the days before the season, which may not be as many. */

/** "24 to 26 Dec", "28 Dec to 3 Jan", or one day as itself. */
export function daysWords(from: string, to: string): string {
  if (from === to) return dayLabel(from);
  const start = from.slice(0, 7) === to.slice(0, 7) ? String(Number(from.slice(8))) : dayLabel(from);
  return `${start} to ${dayLabel(to)}`;
}

/** One decimal under ten, where rounding would hide the difference; whole numbers above. */
function plain(n: number): string {
  if (n > 0 && n < 0.05) return "under 0.1";
  return String(n < 9.95 ? Number(n.toFixed(1)) : Math.round(n));
}

export const perDay = (s: SeasonDays) => plain(s.visits / s.days);

/** How many in every hundred visits, or null when nobody came. */
export const inHundred = (n: number, visits: number) => (visits > 0 ? plain((n / visits) * 100) : null);

const cameBefore = (before: SeasonDays | null) => (before && before.visits > 0 ? before : null);

/** Which days these are, and which stand beside them. */
export function spanWords(s: SeasonDays & { running: boolean; before: SeasonDays | null }): string {
  const days = `${daysWords(s.from, s.to)}${s.running ? " so far" : ""}`;
  const came = cameBefore(s.before);
  return came ? `${days}, beside ${daysWords(came.from, came.to)}` : `${days}. Nobody came in the days before, so there is nothing to compare yet.`;
}

/** The line under a number: what it comes to a day, or in a hundred visits, beside the same before the season. */
export function besideWords(what: "visits" | "products" | "bags", now: SeasonDays, before: SeasonDays | null): string {
  const came = cameBefore(before);
  if (what === "visits") return `${perDay(now)} a day${came ? `, ${perDay(came)} a day before` : ""}`;
  const n = inHundred(now[what], now.visits);
  const was = came && inHundred(came[what], came.visits);
  if (n === null) return was ? `No visits yet, ${was} in 100 before` : "No visits yet";
  return `${n} in 100 visits${was ? `, ${was} before` : ""}`;
}
