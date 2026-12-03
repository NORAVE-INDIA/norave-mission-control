import { z } from "zod";

const when = z.string().nullish().transform((v) => v ?? null);

/** One size and its code on the Barcodes page, or one retired code under Replaced. */
export const barcodeRowSchema = z.object({
  variant_id: z.string(),
  product_id: z.string(),
  product_name: z.string(),
  sku: z.string(),
  size: z.string(),
  code: z.string(),
  kind: z.string(),
  set_at: when,
  set_by: z.string().default(""),
  retired_at: when,
  reason: z.string().nullish().transform((v) => v ?? ""),
  replaced_by: z.string().nullish().transform((v) => v ?? ""),
});
export type BarcodeRow = z.infer<typeof barcodeRowSchema>;

export const barcodePageSchema = z.object({
  items: z.array(barcodeRowSchema),
  total: z.number(),
  counts: z.object({ none: z.number(), inhouse: z.number(), gs1: z.number(), replaced: z.number() }),
});
export type BarcodePage = z.infer<typeof barcodePageSchema>;

export const importResultSchema = z.object({
  lines: z.array(z.object({ line: z.number(), sku: z.string(), code: z.string(), product_name: z.string(), size: z.string(), problem: z.string() })),
  saved: z.number(),
});
export type ImportResult = z.infer<typeof importResultSchema>;

export const historySchema = z.object({
  items: z.array(
    z.object({ code: z.string(), kind: z.string(), status: z.string(), set_at: z.string(), set_by: z.string(), retired_at: when, reason: z.string() }),
  ),
});
export type BarcodeHistory = z.infer<typeof historySchema>["items"];

/** How many sizes got an in-house code, and why the run stopped early when it did. */
export const givenSchema = z.object({ given: z.number(), stopped: z.string().nullish().transform((v) => v ?? "") });
export const changedSchema = z.object({ code: z.string(), kind: z.string() });

/** Why a barcode changes, as the server takes it. */
export const CHANGE_REASONS = [
  { value: "moved_to_gs1", label: "Moved to GS1" },
  { value: "printed_wrong", label: "Label printed wrong" },
  { value: "supplier", label: "Supplier code" },
  { value: "other", label: "Other" },
] as const;
export type ChangeReason = (typeof CHANGE_REASONS)[number]["value"];
