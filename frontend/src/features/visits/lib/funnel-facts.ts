import type { CollectionRow } from "../api/schemas";
import type { FunnelRow, Range } from "./visits";

/** The most collections named: enough to say what pulled people in. */
const TOP = 5;

/**
 * What Read it for me reads (E8d): the days, each step's count with the share the screen shows, and the collections
 * most visited, for one side of the store when the screen shows one. Only the numbers on the screen, nothing about a person.
 */
export function funnelFacts(range: Range, rows: readonly FunnelRow[], collections: readonly CollectionRow[], side = ""): string {
  const steps = rows.map((r) => `${r.label}: ${r.count}${r.kept === null ? "" : ` (${r.kept}% ${r.keptOf === "visits" ? "of visits" : "of the step before carried on"})`}`);
  const top = collections.slice(0, TOP).map((c) => `${c.name}: ${c.visits} visits, ${c.products} opened a product, ${c.sizes} chose a size`);
  return [`Days: ${range.from} to ${range.to}`, ...(side ? [`Only visits that opened: ${side}`] : []), ...steps, ...(top.length ? ["Collections most visited:", ...top] : [])].join("\n");
}
