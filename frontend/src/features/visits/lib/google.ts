import type { GoogleRow, GoogleSearch } from "../api/schemas";

/** Google's own results for a search, to see what people see. */
export function googleResultsHref(words: string): string {
  return `https://www.google.com/search?${new URLSearchParams({ q: words })}`;
}

/** The store page a row is about, or null for a page that is not on the store itself. */
export function storePageHref(storeUrl: string, key: string): string | null {
  if (!key.startsWith("/")) return null;
  return `${storeUrl.replace(/\/+$/, "")}${key.split("/").map(encodeURIComponent).join("/")}`;
}

/** Google's average place, 1 being the top: "3.4", or "None" when the store was not shown. */
export function placeWords(place: number): string {
  return place > 0 ? place.toFixed(1) : "None";
}

/** Which of the page's faces to show. "numbers" also covers the first load, drawn as skeletons. */
export type GoogleState = "connect" | "waiting" | "outside" | "quiet" | "numbers";

export function googleState(g: GoogleSearch | undefined): GoogleState {
  if (!g) return "numbers";
  if (!g.through) return g.connected ? "waiting" : "connect";
  if (g.days.length === 0) return "outside";
  return g.shown === 0 ? "quiet" : "numbers";
}

export const LISTS = ["searches", "pages"] as const;
export type GoogleList = (typeof LISTS)[number];

export function listOf(value: string | null): GoogleList {
  return value === "pages" ? "pages" : "searches";
}

export function rowHref(list: GoogleList, row: GoogleRow, storeUrl: string): string | null {
  return list === "searches" ? googleResultsHref(row.key) : storePageHref(storeUrl, row.key);
}
