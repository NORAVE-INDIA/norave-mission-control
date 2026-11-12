import type { VaultItem } from "../api/schemas";

export type VaultGroup = { category: string; items: VaultItem[] };

/** Groups items by category, categories A to Z, items keep the server's order inside each. */
export function groupByCategory(items: readonly VaultItem[]): VaultGroup[] {
  const map = new Map<string, VaultItem[]>();
  for (const item of items) {
    const list = map.get(item.category);
    if (list) list.push(item);
    else map.set(item.category, [item]);
  }
  return [...map.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([category, list]) => ({ category, items: list }));
}
