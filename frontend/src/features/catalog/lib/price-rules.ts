import { z } from "zod";

import { MAX_PRICE_PAISE } from "@/lib/money";

export const NOTE_MAX = 200;
/** A price may start a minute in the past, as the server allows. */
export const PAST_GRACE_MS = 60_000;

export type PriceKind = "regular" | "sale";

/** What the price dialog collects. Prices are paise, null while empty or not a price. */
export type PriceFormValues = {
  price: number | null;
  mrp: number | null;
  startsNow: boolean;
  startsAt: string;
  endsAt: string;
  note: string;
  variantIds: string[];
};

/** The server's rules, so the obvious mistakes show before saving. The server still decides. */
export function priceFormSchema(kind: PriceKind, now: Date = new Date()) {
  const t = (iso: string) => new Date(iso).getTime();
  return z
    .object({
      price: z.number().nullable(),
      mrp: z.number().nullable(),
      startsNow: z.boolean(),
      startsAt: z.string(),
      endsAt: z.string(),
      note: z.string().max(NOTE_MAX, `Keep the note to ${NOTE_MAX} characters.`),
      variantIds: z.array(z.string()).min(1, "Pick at least one variant.").max(60),
    })
    .superRefine((v, ctx) => {
      const add = (path: string, message: string) => ctx.addIssue({ code: "custom", path: [path], message });
      if (v.price === null || v.price <= 0) add("price", "Enter a price.");
      else if (v.price > MAX_PRICE_PAISE) add("price", "The most is Rs 10,00,000.");
      if (kind === "regular") {
        if (v.mrp === null || v.mrp <= 0) add("mrp", "Enter the MRP.");
        else if (v.price !== null && v.price > v.mrp) add("price", "The price cannot be above the MRP.");
      }
      if (!v.startsNow) {
        if (!v.startsAt) add("startsAt", "Pick when it starts.");
        else if (t(v.startsAt) < now.getTime() - PAST_GRACE_MS) add("startsAt", "The start cannot be in the past.");
      }
      if (kind === "sale") {
        if (!v.endsAt) add("endsAt", "Pick when the sale ends.");
        else {
          const start = v.startsNow ? now.getTime() : v.startsAt ? t(v.startsAt) : null;
          if (t(v.endsAt) <= now.getTime()) add("endsAt", "The sale must end in the future.");
          else if (start !== null && t(v.endsAt) <= start) add("endsAt", "The sale must end after it starts.");
        }
      }
    });
}

/** Discount as a whole percent, for "20% off Rs 1,499". null when it is not a discount. */
export function discountPercent(sale: number | null, regular: number | null): number | null {
  if (sale === null || regular === null || regular <= 0 || sale >= regular || sale <= 0) return null;
  return Math.round(((regular - sale) / regular) * 100);
}

/**
 * True when a price sits where the GST rate flips: between limit plus the lower rate and
 * limit plus the higher rate (Rs 2,625 to Rs 2,950 for 5 and 18 percent and Rs 2,500).
 */
export function inBandEdge(price: number | null, limitPaise: number | null | undefined, lowRate: number | null | undefined, highRate: number | null | undefined): boolean {
  if (price === null || !limitPaise || lowRate == null || highRate == null) return false;
  // Whole number maths, so Rs 2,625 exactly is inside.
  return price * 100 >= limitPaise * (100 + lowRate) && price * 100 <= limitPaise * (100 + highRate);
}

/** For a live product a later price switches by the clock, within 30 minutes after its start. */
export const SWITCH_NOTE = "within 30 minutes after it";
