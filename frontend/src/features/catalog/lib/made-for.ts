import type { Side } from "@/components/shared/side-tabs";

/** Who a product is for (R4): the three choices, in the server's words and the screen's. */
export const MADE_FOR = [
  { value: "men", label: "Men" },
  { value: "women", label: "Women" },
  { value: "everyone", label: "Everyone" },
] as const;

export type MadeFor = (typeof MADE_FOR)[number]["value"];

/** Whether a piece made for madeFor shows on a side of the store; a look on both sides takes any piece. The server's FitsSide. */
export function fitsSide(madeFor: string, side: Side | "both"): boolean {
  return side === "both" || madeFor === side || madeFor === "everyone";
}

/** "Made for men", for a piece the other side leaves out. */
export function madeForText(madeFor: string): string {
  return `Made for ${madeFor === "women" ? "women" : madeFor === "everyone" ? "everyone" : "men"}`;
}
