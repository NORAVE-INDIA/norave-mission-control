/**
 * How close a typed word is to a name, from 0 (nothing alike) to 1 (the same), for the search bar's pages (Phase 1).
 * The same idea as the database's pg_trgm: names that share most of their three letter pieces are close, so a typo
 * ("navigaton", "chelsae") or half a word still finds what was meant.
 */

function trigrams(s: string): Set<string> {
  const out = new Set<string>();
  for (const word of s.split(/\s+/).filter(Boolean)) {
    const w = `  ${word} `;
    for (let i = 0; i + 3 <= w.length; i++) out.add(w.slice(i, i + 3));
  }
  return out;
}

const fold = (s: string) => s.toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "").trim();

/** The share of the typed text's pieces found in the name: a short query inside a long name still scores high. */
function wordSimilarity(query: string, text: string): number {
  const q = trigrams(query);
  if (q.size === 0) return 0;
  const t = trigrams(text);
  let shared = 0;
  for (const g of q) if (t.has(g)) shared++;
  return shared / q.size;
}

/** Below this a page is not shown: about one wrong letter in a short word still passes. */
export const MIN_SCORE = 0.45;

/** The best match of the typed text against a name and its other words. A name that starts with it wins. */
export function fuzzyScore(query: string, names: readonly string[]): number {
  const q = fold(query);
  if (q.length < 2) return 0;
  let best = 0;
  for (const raw of names) {
    const n = fold(raw);
    if (!n) continue;
    if (n === q) return 1;
    if (n.startsWith(q) || n.split(/\s+/).some((w) => w.startsWith(q))) best = Math.max(best, 0.95);
    else if (n.includes(q)) best = Math.max(best, 0.85);
    else best = Math.max(best, wordSimilarity(q, n) * 0.8);
  }
  return best;
}
