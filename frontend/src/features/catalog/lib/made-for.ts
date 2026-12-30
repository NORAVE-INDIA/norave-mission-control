import type { Side } from "@/components/shared/side-tabs";

/** Who a product is for (R4): the three choices, in the server's words and the screen's. */
export const MADE_FOR = [
  { value: "men", label: "Men", description: "Shows in the men's store only." },
  { value: "women", label: "Women", description: "Shows in the women's store only." },
  { value: "everyone", label: "Everyone", description: "Shows in both. One page, with the same photos, price, sizes and stock." },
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

type InStore = { madeFor: string; side: Side; /** Who may open the women's store. */ women: "off" | "team" | "everyone"; /** Published, so shoppers can meet it. */ live: boolean };

/** What a store does with a piece, in one line. Until everyone can open the women's store, the one shop shows every piece. */
export function sideStatus({ madeFor, side, women, live }: InStore): string {
  if (!fitsSide(madeFor, side)) {
    if (side === "women" || women === "everyone") return "Not here.";
    return live ? "Here for now, until the women's store opens to everyone." : "Shows here once it is published, until the women's store opens to everyone.";
  }
  if (side === "women" && women !== "everyone") return women === "team" ? "Only the team sees the women's store for now." : "Shows here once the women's store is open.";
  return live ? "Shows here." : "Shows here once it is published.";
}
