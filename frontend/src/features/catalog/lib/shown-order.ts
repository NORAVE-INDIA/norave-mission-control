/** The whole order after the ones shown were moved. The ones not shown (not on the store, or on the other side) keep their places. */
export function withShownOrder(all: readonly string[], shown: readonly string[]): string[] {
  const moved = new Set(shown);
  let n = 0;
  return all.map((id) => (moved.has(id) ? shown[n++] : id));
}
