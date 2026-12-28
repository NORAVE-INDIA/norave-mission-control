import { formatDateTime } from "@/lib/format";
import { markdownError } from "@/lib/markdown";

import type { Season } from "../api/schemas";

/**
 * The store's Christmas and New Year look (FESTIVE-WINDOW-PLAN.md W2). The same rules and words as the server (backend
 * internal/site/season.go), so mistakes show while typing. Errors are keyed by the server's field names.
 */

export type SeasonLook = "christmas" | "new_year";
type SeasonDates = Season["christmas"];

export const LOOKS = [
  { id: "christmas", name: "Christmas" },
  { id: "new_year", name: "New Year" },
] as const satisfies readonly { id: SeasonLook; name: string }[];

export const SEASON_MAX = { headline: 60, line: 160, button: 30, closing: 80, ribbon: 60 } as const;

const MINUTE = 60_000;
const stamp = (ms: number) => new Date(ms).toISOString().replace(".000Z", "Z");

/** The usual dates of the season now or next, in IST: Christmas from 20 December, New Year from midnight to 10 January. */
export function usualDates(now: Date): Pick<Season, SeasonLook> {
  const ist = (text: string) => Date.parse(`${text}+05:30`);
  const year = now.getUTCFullYear();
  // The January the season ends in: this one until its last minute is over.
  const jan = now.getTime() < ist(`${year}-01-11T00:00:00`) ? year : year + 1;
  return {
    christmas: { from: stamp(ist(`${jan - 1}-12-20T00:00:00`)), to: stamp(ist(`${jan - 1}-12-31T23:59:00`)) },
    new_year: { from: stamp(ist(`${jan}-01-01T00:00:00`)), to: stamp(ist(`${jan}-01-10T23:59:00`)) },
  };
}

const toMinute = (iso: string) => {
  const at = Date.parse(iso);
  return Number.isNaN(at) ? iso : stamp(Math.floor(at / MINUTE) * MINUTE);
};
const minutes = (d: SeasonDates): SeasonDates => ({ from: toMinute(d.from), to: toMinute(d.to) });
const words = (w: Season["words"][SeasonLook]) => ({ headline: w.headline.trim(), line: w.line.trim(), button: w.button.trim(), closing: w.closing.trim(), ribbon: w.ribbon.trim() });
const wordSet = (w: Season["words"]) => ({ christmas: words(w.christmas), new_year: words(w.new_year) });

/** The season as the server stores it, so the same choice never reads as a change. */
export function trimSeason(s: Season): Season {
  return {
    look: s.look,
    christmas: minutes(s.christmas),
    new_year: minutes(s.new_year),
    strength: s.strength,
    where: { ...s.where },
    ledge: s.ledge.trim(),
    midnight: { on: s.midnight.on, product: s.midnight.on ? s.midnight.product.trim() : "" },
    evening: s.evening,
    words: wordSet(s.words),
    men_only: s.men_only,
    words_women: wordSet(s.words_women),
  };
}

const span = (d: SeasonDates) => (d.from && d.to ? { from: Date.parse(d.from), to: Date.parse(d.to) } : null);

export function validateSeason(s: Season): Record<string, string> {
  const e: Record<string, string> = {};
  for (const { id } of LOOKS) {
    const d = minutes(s[id]);
    const at = span(d);
    if (d.from && !d.to) e[`season.${id}.to`] = "Set the end too, or clear the start.";
    else if (d.to && !d.from) e[`season.${id}.from`] = "Set the start too, or clear the end.";
    else if (at && at.to <= at.from) e[`season.${id}.to`] = "The end must be after the start.";
    for (const side of ["words", "words_women"] as const) {
      for (const [key, name] of [["headline", "headline"], ["line", "line"], ["button", "button text"], ["closing", "closing line"], ["ribbon", "ribbon words"]] as const) {
        const text = s[side][id][key].trim();
        const field = `season.${side}.${id}.${key}`;
        if (/\p{Cc}/u.test(text)) e[field] = "Remove the special characters.";
        else if (key === "button" || key === "ribbon") {
          if ([...text].length > SEASON_MAX[key]) e[field] = `Keep the ${name} to ${SEASON_MAX[key]} characters or fewer.`;
        } else {
          const msg = markdownError(text, "line", name, SEASON_MAX[key]);
          if (msg) e[field] = msg;
        }
      }
    }
  }
  const [c, n] = [span(minutes(s.christmas)), span(minutes(s.new_year))];
  if (c && n && c.from <= n.to && n.from <= c.to) e["season.new_year.from"] = "Christmas and New Year run at the same time. Start one after the other ends.";
  else if (s.look === "dates" && LOOKS.every(({ id }) => !s[id].from && !s[id].to)) e["season.look"] = "Set the dates of Christmas or New Year first, or pick a look by hand.";
  return e;
}

/** The look the dates show at a moment. The minute a look ends is part of it, as on the store. */
export function dateLook(s: Season, now: Date): SeasonLook | "off" {
  const t = now.getTime();
  return LOOKS.find(({ id }) => { const at = span(s[id]); return at && t >= at.from && t < at.to + MINUTE; })?.id ?? "off";
}

/** One line of what shoppers see with this season published. */
export function seasonLine(s: Season, now: Date): string {
  if (s.look === "off") return "Off, the everyday store";
  const byHand = LOOKS.find(({ id }) => id === s.look);
  if (byHand) return `${byHand.name}, until someone turns it off`;
  const running = LOOKS.find(({ id }) => id === dateLook(s, now));
  if (running) return `By dates, ${running.name} until ${formatDateTime(new Date(s[running.id].to))}`;
  const set = LOOKS.flatMap(({ id, name }) => { const at = span(s[id]); return at ? [{ name, from: at.from }] : []; });
  const next = set.filter((l) => l.from > now.getTime()).sort((a, b) => a.from - b.from)[0];
  if (next) return `By dates, ${next.name} starts ${formatDateTime(new Date(next.from))}`;
  return set.length > 0 ? "By dates, but every date has passed" : "By dates, with no dates yet";
}
