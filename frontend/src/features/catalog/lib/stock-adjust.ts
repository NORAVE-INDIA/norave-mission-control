import { z } from "zod";

export type StockMode = "add" | "remove" | "set";
export type StockReason = "restock" | "adjustment";

export const MODE_LABEL: Record<StockMode, string> = { add: "Add", remove: "Remove", set: "Set exact number" };
export const REASON_LABEL: Record<StockReason, string> = { restock: "Restock", adjustment: "Adjustment" };
export const OPENING_NOTE = "Opening stock";

/** What the stock will be after the change, or null when the quantity is not usable yet. */
export function resultingStock(mode: StockMode, quantity: number | null, onHand: number): number | null {
  if (quantity === null) return null;
  if (mode === "add") return onHand + quantity;
  if (mode === "remove") return onHand - quantity;
  return quantity;
}

/** Restock only makes sense for Add. Anything else is an adjustment. */
export function reasonFor(mode: StockMode, wanted: StockReason): StockReason {
  return mode === "add" ? wanted : "adjustment";
}

/** A note is needed for everything except Add with Restock. */
export function noteRequired(mode: StockMode, reason: StockReason): boolean {
  return !(mode === "add" && reason === "restock");
}

export const adjustFormSchema = z
  .object({
    mode: z.enum(["add", "remove", "set"]),
    quantity: z.string().trim(),
    reason: z.enum(["restock", "adjustment"]),
    note: z.string().trim().max(200, "Keep the note to 200 characters."),
  })
  .superRefine((v, ctx) => {
    const q = /^\d+$/.test(v.quantity) ? Number(v.quantity) : null;
    const min = v.mode === "set" ? 0 : 1;
    if (q === null || q < min || q > 100000) {
      ctx.addIssue({ code: "custom", path: ["quantity"], message: v.mode === "set" ? "Enter a whole number from 0 to 1,00,000." : "Enter a whole number from 1 to 1,00,000." });
    }
    if (noteRequired(v.mode, reasonFor(v.mode, v.reason)) && v.note.length < 3) {
      ctx.addIssue({ code: "custom", path: ["note"], message: "Say why, in at least 3 letters." });
    }
  });
export type AdjustFormValues = z.infer<typeof adjustFormSchema>;
