/** The one event that opens the search bar, from the top bar, the keyboard or a handheld scanner. */
export const SEARCH_EVENT = "norave:search";

/**
 * code: a scanned barcode to look up at once. scan: open the camera straight away. text and note: what to show in the
 * box and the line under it (a handheld scan that is not a barcode Mission Control reads).
 */
export type SearchAsk = { code?: string; scan?: boolean; text?: string; note?: string };

export function openSearch(ask: SearchAsk = {}) {
  window.dispatchEvent(new CustomEvent<SearchAsk>(SEARCH_EVENT, { detail: ask }));
}
