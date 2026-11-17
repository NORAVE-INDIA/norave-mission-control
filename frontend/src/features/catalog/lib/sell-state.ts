/** How a product is sold (S7e): the three choices, one plain hint each, and the words the screens use. */

export const SELL_STATES = [
  { value: "notify", label: "Notify me", description: "Shoppers leave their number or email to hear when it opens. They cannot buy yet." },
  { value: "preorder", label: "Pre-order", description: "Shoppers reserve pieces of an open batch. With no batch open, they leave their details for the next one." },
  { value: "ready", label: "Ready to ship", description: "Shoppers can add it to the bag and buy it now." },
] as const;

export type SellState = (typeof SELL_STATES)[number]["value"];

export function sellStateLabel(value: string): string {
  return SELL_STATES.find((s) => s.value === value)?.label ?? "Notify me";
}

export function sellStateHint(value: string): string {
  return SELL_STATES.find((s) => s.value === value)?.description ?? SELL_STATES[0].description;
}
