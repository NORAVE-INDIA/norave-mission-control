import { z } from "zod";

/** Reviews (Phase 8b), as the API sends them. Buyers write them on the store; the team answers them here. */

const text = z.string().nullish().transform((v) => v ?? "");

export const reviewSchema = z.object({
  id: z.string(),
  stars: z.number(),
  body: text,
  // How the buyer says it fitted (U5): small, true (to size) or large; "" when they did not say. Theirs, never edited.
  fit: z.enum(["", "small", "true", "large"]).catch(""),
  state: z.enum(["waiting", "shown", "hidden"]),
  hide_reason: text,
  photos_shown: z.boolean(),
  photos: z.number(),
  reply: text,
  written_at: z.string(),
  // The version read: sent back with a decision, so words a buyer changed since are never approved unread.
  updated_at: z.string(),
  decided_at: z.string().nullish().transform((v) => v ?? null),
  decided_by: text,
  first_name: text,
  // A buyer's review, written from an order. False: written from the piece's page by someone who has not bought it.
  verified: z.boolean().catch(true),
  product_id: text,
  piece: text,
  size: text,
  colour: text,
  order_id: text,
  number: text,
  test: z.boolean(),
  // Returned or in a return: the store never shows it, whatever is decided.
  went_back: z.boolean(),
});
export type Review = z.infer<typeof reviewSchema>;

export const reviewCountsSchema = z.object({ waiting: z.number(), shown: z.number(), hidden: z.number(), all: z.number() });
export type ReviewCounts = z.infer<typeof reviewCountsSchema>;

export const reviewPageSchema = z.object({ reviews: z.array(reviewSchema), counts: reviewCountsSchema, page: z.number(), size: z.number() });

export const decidedSchema = z.object({ state: z.string() });

export type ReviewAction = "approve" | "approve_words" | "hide" | "reply";

/** The most letters NORAVÉ's reply takes (the store's limit). */
export const MAX_REPLY = 600;

/** Why a review may be hidden, as the published review rules name them (the server's list). */
export const HIDE_REASONS = [
  { value: "abuse", label: "Words our review rules do not allow" },
  { value: "personal", label: "Personal details" },
  { value: "off_topic", label: "Not about the piece" },
  { value: "advertising", label: "Points to another shop or offer" },
] as const;

export const TABS = ["waiting", "shown", "hidden", "all"] as const;
export type ReviewTab = (typeof TABS)[number];

/** The address part of one page of Reviews: tab, page, size and the product, order or person it was opened from. */
export function reviewsQuery(f: { tab: ReviewTab; page: number; size: number; product?: string | null; order?: string | null; person?: string | null }): string {
  const q = new URLSearchParams({ tab: f.tab, page: String(f.page), size: String(f.size) });
  if (f.product) q.set("product", f.product);
  if (f.order) q.set("order", f.order);
  if (f.person) q.set("person", f.person);
  return q.toString();
}

/** Who wrote it, as the store marks it: "Verified buyer, Aarav", or "Not a buyer, Aarav" for one written without an order. */
export function buyerText(r: Pick<Review, "first_name" | "verified">): string {
  const who = r.verified ? "Verified buyer" : "Not a buyer";
  return r.first_name ? `${who}, ${r.first_name}` : who;
}

/** Where a review stands, in words. */
export function reviewStateText(r: Pick<Review, "state" | "hide_reason" | "photos" | "photos_shown">): string {
  if (r.state === "waiting") return "Waiting to be read";
  if (r.state === "hidden") return `Hidden: ${HIDE_REASONS.find((h) => h.value === r.hide_reason)?.label.toLowerCase() ?? "a review rule"}`;
  if (r.photos > 0 && !r.photos_shown) return "Shown on the store, without its photos";
  return "Shown on the store";
}

/** The piece as the buyer chose it: "Classic Belt, size 34, Black". */
const FIT_TEXT = { small: "Fit: runs small", true: "Fit: true to size", large: "Fit: runs large" } as const;

/** How the buyer says the piece fitted, "Fit: true to size", or "" when they did not say. */
export const fitText = (r: Pick<Review, "fit">): string => (r.fit ? FIT_TEXT[r.fit] : "");

export function pieceText(r: Pick<Review, "piece" | "size" | "colour">): string {
  return [r.piece || "A piece", r.size ? `size ${r.size}` : "", r.colour].filter(Boolean).join(", ");
}
