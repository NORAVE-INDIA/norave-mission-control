/** How many products a category holds and how many of them a shopper can open, in plain words (E3b). */
export function liveCountLine(total: number, live: number): string {
  if (total === 0) return "No products yet";
  const all = total === 1 ? "1 product" : `${total} products`;
  if (live === total) return total === 1 ? "1 product, live" : `${all}, all live`;
  return live === 0 ? `${all}, none live yet` : `${all}, ${live} live`;
}
