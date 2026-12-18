import { z } from "zod";

export const batchStateSchema = z.enum(["planned", "open", "closed", "being_made", "ready", "dispatched", "called_off"]);
export type BatchState = z.infer<typeof batchStateSchema>;

export const batchActionSchema = z.enum(["edit", "open", "close", "go_ahead", "extend", "call_off", "arrive", "dispatch"]);
export type BatchAction = z.infer<typeof batchActionSchema>;

/** Which batches a list shows: every one (""), or those a total above it counts (the server's BatchShows). */
export const BATCH_SHOWS = ["open", "moving", "due"] as const;
export type BatchShow = (typeof BATCH_SHOWS)[number] | "";

export const batchSchema = z.object({
  id: z.string(),
  product_id: z.string(),
  product_name: z.string(),
  product_slug: z.string(),
  number: z.number().int(),
  label: z.string(),
  pieces: z.number().int(),
  go_ahead: z.number().int(),
  held: z.number().int(),
  opens_on: z.string(),
  closes_on: z.string(),
  dispatch_by: z.string(),
  first_dispatch_by: z.string().nullable(),
  state: batchStateSchema,
  taking: z.boolean(),
  days_to_dispatch: z.number().int(),
  clock_red: z.boolean(),
  // Unknown actions from a newer server are dropped, not failed.
  actions: z.array(z.string()).transform((a) => a.filter((x): x is BatchAction => batchActionSchema.safeParse(x).success)),
  version: z.number().int(),
  created_at: z.string(),
});
export type Batch = z.infer<typeof batchSchema>;

export const batchSizeSchema = z.object({
  variant_id: z.string(),
  size: z.string(),
  colour: z.string(),
  sku: z.string(),
  held: z.number().int(),
});
export type BatchSize = z.infer<typeof batchSizeSchema>;

export const batchNumberSchema = z.object({
  no: z.number().int(),
  variant_id: z.string(),
  size: z.string(),
  colour: z.string(),
  order_id: z.string(),
  state: z.enum(["held", "freed"]),
  held_at: z.string(),
  freed_at: z.string().nullable(),
});
export type BatchNumber = z.infer<typeof batchNumberSchema>;

export const batchDetailSchema = batchSchema.extend({
  maker_name: z.string(),
  cost_paise: z.number().int().nullable(),
  notes: z.string(),
  opened_at: z.string().nullable(),
  closed_at: z.string().nullable(),
  went_ahead_at: z.string().nullable(),
  extended_at: z.string().nullable(),
  arrived_at: z.string().nullable(),
  dispatched_at: z.string().nullable(),
  called_off_at: z.string().nullable(),
  sizes: z.array(batchSizeSchema),
  numbers: z.array(batchNumberSchema),
  list_people: z.number().int(),
  list_untold: z.number().int(),
  /** The purchase order that fills it (Phase 12a); id empty for someone who may not open purchase orders. */
  purchase_order: z
    .object({
      id: z.string(),
      number: z.string(),
      state: z.string(),
      vendor_name: z.string().optional(),
      // The maker's BIS line (12d), for people who see purchase orders.
      bis: z.object({ state: z.enum(["none", "valid", "ending", "ended"]), until: z.string() }).nullable().optional(),
    })
    .nullable()
    .optional(),
});
export type BatchDetail = z.infer<typeof batchDetailSchema>;

export const batchListSchema = z.object({
  items: z.array(batchSchema),
  total: z.number(),
  page: z.number(),
  size: z.number(),
  /** Which list this page is, so a page kept on screen while the next loads is never shown under another chip. */
  show: z.enum(["", ...BATCH_SHOWS]).default(""),
  totals: z.object({ open: z.number(), reserved: z.number(), due: z.number() }),
});

/** A planned batch as the form sends it: days as YYYY-MM-DD. */
export type BatchInput = {
  pieces: number;
  go_ahead: number;
  opens_on: string;
  closes_on: string;
  dispatch_by: string;
  notes: string;
};

/** One round of refunding a batch's orders before it is called off. */
export const batchRefundsSchema = z.object({
  refunded: z.number().int(),
  left: z.number().int(),
  failed: z.array(z.object({ number: z.string(), message: z.string() })),
});
export type BatchRefunds = z.infer<typeof batchRefundsSchema>;
