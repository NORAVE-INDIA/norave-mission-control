import type { BarListItem } from "@/components/charts/bar-list";
import { formatPaise } from "@/lib/money";

import type { SearchLogData, SearchReading, Understood } from "../api/search-log";

/** The list's filters: every search, or one kind that went wrong. The same keys as the server's. */
export const SHOWS = [{ value: "all" }, { value: "nothing" }, { value: "let_go" }, { value: "closed" }, { value: "rules" }] as const;

/** Why the store's own rules read a search Groq was asked to read, in plain words. */
const FELL_BACK: Record<string, string> = {
  no_key: "no Groq key",
  resting: "Groq was resting after a refusal",
  minute_full: "the minute's share was used",
  failed: "Groq failed or was slow",
  empty: "Groq read nothing",
};

/** A part the search let go of, or the shopper closed, as the shopper would say it. */
const PART: Record<string, string> = {
  collections: "kind of piece",
  colours: "colour",
  sizes: "size",
  price: "price",
  offers: "offers",
  ready: "ready to ship",
  occasion: "occasion",
  sort: "order",
  words: "words",
};

const plural = (n: number, one: string, many: string) => `${n.toLocaleString("en-IN")} ${n === 1 ? one : many}`;

/** The bars of searches that went wrong; each opens its own list. */
export function wrongBars(t: SearchLogData["totals"]): BarListItem[] {
  const of = (n: number) => (t.searches ? `${Math.round((n / t.searches) * 100)}% of searches` : undefined);
  const bar = (key: string, label: string, n: number): BarListItem => ({ key, label, value: n, valueText: n.toLocaleString("en-IN"), hint: of(n) });
  return [
    bar("nothing", "Nothing found", t.nothing_found),
    bar("let_go", "A wish let go", t.let_go),
    bar("closed", "A chip closed", t.closed),
    bar("rules", "AI could not read it", fellBack(t)),
  ];
}

const REASONS = ["no_key", "resting", "minute_full", "failed", "empty"] as const;
/** Searches AI was asked to read and the store's own rules read instead. Short ones never go to AI, so they are not here. */
const fellBack = (t: SearchLogData["totals"]) => REASONS.reduce((n, k) => n + t[k], 0);

/** Why the store's rules read the searches AI could not, in one line, or "" when there were none. */
export function rulesLine(t: SearchLogData["totals"]): string {
  const parts = REASONS.filter((k) => t[k] > 0).map((k) => `${t[k].toLocaleString("en-IN")} because ${FELL_BACK[k]}`);
  return parts.length ? `The store's own rules read ${plural(fellBack(t), "search", "searches")}: ${parts.join(", ")}.` : "";
}

/** How Groq did: its usual time, and the searches read from memory so Groq was not asked again. "" with no AI reading. */
export function groqLine(t: SearchLogData["totals"]): string {
  // Groq was asked for every AI reading it did not remember, and for the ones that failed or came back empty.
  const remembered = Math.max(0, t.by_ai - (t.groq_calls - t.failed - t.empty));
  const parts = [];
  if (t.groq_calls) parts.push(`Groq answered in ${(t.avg_ms / 1000).toFixed(1)} seconds on average.`);
  if (remembered) parts.push(`${plural(remembered, "search was", "searches were")} read from memory, so Groq was not asked again.`);
  return parts.join(" ");
}

/** Who read one search: AI, or the store's rules and why. */
export function readerText(r: SearchReading): string {
  if (r.by === "ai") return r.groq_called ? `AI in ${(r.ms / 1000).toFixed(1)} seconds` : "AI, remembered from earlier";
  return FELL_BACK[r.fell_back] ? `Store's rules, ${FELL_BACK[r.fell_back]}` : "Read by the store itself";
}

/** What the store read, in one line: the kind, colour, size, price, offers, stock, occasion and words. */
export function readText(u: Understood): string {
  const out: string[] = [];
  if (u.collections?.length) out.push(u.collections.map((c) => c.name).join(" or "));
  if (u.colours?.length) out.push(u.colours.join(" or "));
  if (u.sizes?.length) out.push(`size ${u.sizes.join(" or ")}`);
  const min = u.min_price_paise ?? 0;
  const max = u.max_price_paise ?? 0;
  if (min && max) out.push(`${formatPaise(min)} to ${formatPaise(max)}`);
  else if (max) out.push(`under ${formatPaise(max)}`);
  else if (min) out.push(`from ${formatPaise(min)}`);
  if (u.offers) out.push("on offer");
  if (u.ready) out.push("ready to ship");
  if (u.occasion) out.push(`for ${u.occasion}`);
  if (u.words?.length) out.push(u.words.join(" "));
  if (u.sort === "price_asc") out.push("cheapest first");
  if (u.sort === "price_desc") out.push("dearest first");
  return out.join(", ");
}

/** Parts named by the store, as plain words: "size, price". */
export function partsText(parts: readonly string[] | null | undefined): string {
  return (parts ?? []).map((p) => PART[p] ?? p).join(", ");
}

/** The store's search for the same words, to see what the shopper saw. The store serves its new design (which reads
 * searches with AI) at this same address to the devices Mission Control's design switch allows; /v2 itself is closed. */
export function storeSearchHref(storeUrl: string, words: string): string {
  return `${storeUrl.replace(/\/+$/, "")}/search?${new URLSearchParams({ q: words })}`;
}
