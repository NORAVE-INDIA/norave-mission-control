import { z } from "zod";

/** The shapes the order routes answer with (backend internal/orders). */

const text = z.string().nullish().transform((v) => v ?? "");
const when = z.string().nullish().transform((v) => v ?? null);
const nos = z.array(z.number()).nullish().transform((v) => v ?? []);

export const orderRowSchema = z.object({
  id: z.string(),
  number: z.string(),
  shopper: text,
  email: text,
  status: z.string(),
  total_paise: z.number(),
  pieces: z.number(),
  // The order's version, for packing together from the list (13b-4); a batch's list leaves it out.
  version: z.number().default(0),
  pay_method: text,
  pay_status: text,
  piece_nos: nos,
  is_test: z.boolean(),
  // A gift (U7): no prices go in its box.
  gift: z.boolean().default(false),
  created_at: z.string(),
  paid_at: when,
  // When it should leave us (YYYY-MM-DD), and whether a pre-order piece waits for its batch to arrive (S10a1-1).
  leave_by: text,
  waiting: z.boolean().nullish().transform((v) => v ?? false),
  waiting_batch: z.number().nullish().transform((v) => v ?? 0),
  courier: text,
  tracking: text,
  shipped_at: when,
  delivered_at: when,
  hold_reason: text,
  // When the shopper asked to cancel, while the request waits for a decision (S10a1-2).
  cancel_requested_at: when,
  road_days: z.number(),
  long_on_road: z.boolean(),
  came_back: z.boolean(),
  // A return or exchange in progress (5b2): its step, empty when none, and whether a piece changes size.
  return_state: text,
  return_exchange: z.boolean().default(false),
});
export type OrderRow = z.infer<typeof orderRowSchema>;

export const orderPageSchema = z.object({ items: z.array(orderRowSchema), total: z.number(), page: z.number(), size: z.number() });

export const addressSchema = z.object({
  name: text,
  phone: text,
  line1: text,
  line2: text,
  landmark: text,
  city: text,
  state: text,
  state_code: text,
  pincode: text,
  note: text,
  gstin: text,
});
export type Address = z.infer<typeof addressSchema>;

export const lineSchema = z.object({
  id: z.string(),
  product_name: z.string(),
  sku: text,
  size: text,
  colour: text,
  unit_price_paise: z.number(),
  quantity: z.number(),
  line_total_paise: z.number(),
  /** A redeem code's saving on this line (Phase 7). */
  discount_paise: z.number().default(0),
  batch_id: text,
  batch_number: z.number(),
  dispatch_by: text,
  piece_nos: nos,
  // False while a pre-order piece's batch has not arrived, so the order cannot be packed yet.
  arrived: z.boolean().nullish().transform((v) => v ?? true),
  /** The size's barcode now, "" when it has none: packing checks each piece by scanning it (Phase 3). */
  barcode: z.string().nullish().transform((v) => v ?? ""),
  /** Every code the size ever had, so a piece still wearing a replaced label scans too. */
  barcodes: z.array(z.string()).nullish().transform((v) => v ?? []),
  /** On an exchange order (5b5): the shopper's own piece going back to them, not a new one. */
  sent_back: z.boolean().default(false),
});
export type Line = z.infer<typeof lineSchema>;

export const paymentSchema = z.object({
  id: z.string(),
  engine: z.string(),
  mode: z.string(),
  provider_order_id: text,
  provider_payment_id: text,
  amount_paise: z.number(),
  status: z.string(),
  method: text,
  failure_reason: text,
  captured_at: when,
  created_at: z.string(),
});
export type Payment = z.infer<typeof paymentSchema>;

export const refundSchema = z.object({
  id: z.string(),
  amount_paise: z.number(),
  reason: text,
  provider_refund_id: text,
  status: z.string(),
  by: text,
  created_at: z.string(),
  updated_at: z.string(),
});
export type Refund = z.infer<typeof refundSchema>;

export const eventSchema = z.object({ from: text, to: z.string(), by: text, note: text, at: z.string() });
export type OrderEvent = z.infer<typeof eventSchema>;

export const emailSchema = z.object({ kind: z.string(), status: z.string(), at: z.string() });
export type OrderEmail = z.infer<typeof emailSchema>;

/** A credit note on an order's invoice; return_number is the return it settles (5b5), "" for the whole order. */
const creditNoteSchema = z.object({
  id: z.string(),
  number: z.string(),
  date: z.string(),
  reason: z.string(),
  return_number: text,
  total_paise: z.number().default(0),
});

export const orderDetailSchema = z.object({
  id: z.string(),
  number: z.string(),
  email: text,
  customer_id: text,
  status: z.string(),
  subtotal_paise: z.number(),
  shipping_paise: z.number(),
  discount_paise: z.number(),
  /** The redeem code the order was made with, or "". */
  code: z.string().default(""),
  total_paise: z.number(),
  shopper: text,
  address: addressSchema.nullish().transform((v) => v ?? null),
  pay_engine: text,
  pay_mode: text,
  is_test: z.boolean(),
  created_at: z.string(),
  paid_at: when,
  cancelled_at: when,
  cancel_reason: text,
  version: z.number(),
  courier: text,
  tracking: text,
  tracking_url: text,
  shipped_at: when,
  delivered_at: when,
  // What the courier charged, typed at dispatch; null when not typed or not shown to this role.
  charge_paise: z.number().nullish().transform((v) => v ?? null),
  lines: z.array(lineSchema),
  payments: z.array(paymentSchema),
  refunds: z.array(refundSchema),
  timeline: z.array(eventSchema),
  emails: z.array(emailSchema).nullish().transform((v) => v ?? []),
  // Set while the order is held (13b-2a). Notes come only to people who see contact details.
  hold: z.object({ reason: z.string(), by: text, at: z.string() }).nullish().transform((v) => v ?? null),
  // Back with us (13b-3c), waiting to be sent again or refunded.
  came_back: z.object({ reason: z.string(), words: z.string(), note: z.string(), by: text, at: z.string() }).nullish().transform((v) => v ?? null),
  // The box it went out in (13b-3b), once packed.
  box: z
    .object({ weight_g: z.number(), length_cm: z.number(), width_cm: z.number(), height_cm: z.number(), by: text, at: z.string(), has_photo: z.boolean(), photo_by: text, photo_at: z.string().nullable() })
    .nullish()
    .transform((v) => v ?? null),
  // The address check before dispatch (5a1): what it found on the current address, in words; null when nothing.
  address_check: z
    .object({ problems: z.array(z.string()), checked_at: z.string(), fine_by: z.string().default(""), fine_at: z.string().nullish().transform((v) => v ?? null) })
    .nullish()
    .transform((v) => v ?? null),
  // The Shiprocket booking (5a2): courier and tracking once taken; the price only for people who see parcel charges,
  // the label only for people who see the address. cancellable: a booking the order did not leave with.
  booking: z
    .object({
      courier: z.string(),
      tracking: z.string(),
      rate_paise: z.number().nullish().transform((v) => v ?? null),
      days: z.number().nullish().transform((v) => v ?? null),
      pickup_on: z.string().nullish().transform((v) => v ?? null),
      pickup_error: z.string().default(""),
      label_url: z.string().default(""),
      by: z.string(),
      at: z.string(),
      busy: z.boolean(),
      cancellable: z.boolean(),
    })
    .nullish()
    .transform((v) => v ?? null),
  notes: z.array(z.object({ body: z.string(), by: text, at: z.string() })).nullish().transform((v) => v ?? []),
  // The address form's states, sent only while the address can still be changed (13b-2b).
  states: z.array(z.object({ code: z.string(), name: z.string() })).nullish().transform((v) => v ?? []),
  // The GST invoice issued at packing (13c-1); only for people who pack or keep the invoices.
  invoice: z
    .object({
      id: z.string(),
      number: z.string(),
      status: z.string(),
      // The latest credit note: the order refunded after it left us (13b-3d), or a settled return (5b5).
      credit_note: creditNoteSchema.nullish().transform((v) => v ?? null),
      // Every credit note of the invoice, in series order: one per settled return (5b5).
      credit_notes: z.array(creditNoteSchema).nullish().transform((v) => v ?? []),
      eway_needed: z.boolean().default(false),
    })
    .nullish()
    .transform((v) => v ?? null),
  // The e-way bill number typed at packing, only while the invoice needs one (13e).
  eway: z.object({ number: z.string(), entered_by_name: z.string(), entered_at: z.string().nullable() }).nullish().transform((v) => v ?? null),
  // The GST receipt for the money and the refund voucher when it went back (13c-4), numbered by the store.
  vouchers: z.array(z.object({ kind: z.enum(["receipt", "refund"]), number: z.string(), amount_paise: z.number(), issued_on: z.string() })).default([]),
  // Where the parcel is from the courier's scans (tracking step T4), and the key of the shopper's own tracking page.
  parcel: z
    .object({
      step: z.string(),
      expected_by: z.string().nullable(),
      last_tracked_at: z.string().nullable(),
      events: z.array(z.object({ at: z.string(), step: z.string(), city: z.string(), activity: z.string() })),
    })
    .nullish()
    .transform((v) => v ?? null),
  track_key: z.string().default(""),
  // An exchange order (5b5): the order whose return it settles, by id and number; "" for any other order.
  exchange_of_id: text,
  exchange_of: text,
  // A gift (U7): no prices in the box. The note only for people who see contact details; gift_has_note for everyone.
  gift: z.boolean().default(false),
  gift_note: text,
  gift_has_note: z.boolean().default(false),
  // The card's typeface holds every sign of the note (an emoji it does not).
  gift_printable: z.boolean().default(false),
  // Help with this order on it, the newest first (S10a1-3).
  tickets: z
    .array(z.object({ id: z.string(), number: z.string(), topic: z.string(), state: z.enum(["open", "answered", "closed"]), opened_at: z.string() }))
    .nullish()
    .transform((v) => v ?? []),
  // The shopper's return and exchange requests, the newest first (5b2). photos is how many came with it.
  returns: z
    .array(
      z.object({
        number: z.string(),
        state: z.enum(["asked", "approved", "refused", "pickup_booked", "on_its_way", "arrived", "refunded", "exchanged", "settled", "called_off"]),
        exchange: z.boolean(),
        refuse_reason: text,
        asked_at: z.string(),
        closed_at: when,
        decided_at: when,
        decided_by: text,
        photos: z.number(),
        // Each piece, and once it is back how many are still to check and the checks made (5b4).
        pieces: z.array(
          z.object({
            line: text,
            name: z.string(),
            size: text,
            colour: text,
            quantity: z.number(),
            reason: z.enum(["damaged", "wrong", "size"]),
            new_size: text,
            left: z.number().default(0),
            checks: z
              .array(
                z.object({
                  id: z.string(),
                  quantity: z.number(),
                  fine: z.boolean(),
                  why: z.enum(["", "worn", "tags_off", "damaged", "other"]),
                  note: text,
                  photo: z.boolean(),
                  by: text,
                  at: z.string(),
                }),
              )
              .nullish()
              .transform((v) => v ?? []),
            // Once settled (5b5): refund, new_size or send_back, and what its refund gave back.
            outcome: z.enum(["", "refund", "new_size", "send_back"]).catch(""),
            refund_paise: z.number().default(0),
          }),
        ),
        // Once settled (5b5): who settled it, why pieces were sent back, the exchange order and the request's refund.
        settled_by: text,
        send_back_reason: text,
        exchange_order_id: text,
        exchange_number: text,
        refund: z.enum(["", "pending", "processed", "failed"]).catch(""),
        refund_paise: z.number().default(0),
        // The pickup once one is booked or being booked (5b3): what the store keeps, and the Shiprocket booking.
        pickup: z
          .object({ courier: text, tracking: text, pickup_on: text, pickup_error: text, shiprocket: z.boolean(), by: text, busy: z.boolean() })
          .nullish()
          .transform((v) => v ?? null),
      }),
    )
    .nullish()
    .transform((v) => v ?? []),
  // The shopper's requests to cancel, the newest first (S10a1-2). accept_by is set while one is open.
  cancel_requests: z
    .array(
      z.object({
        state: z.enum(["open", "accepted", "kept"]),
        reason: text,
        requested_at: z.string(),
        decided_at: when,
        decided_by: text,
        note: text,
        accept_by: when,
      }),
    )
    .nullish()
    .transform((v) => v ?? []),
});
export type OrderDetail = z.infer<typeof orderDetailSchema>;

export const cancelledSchema = z.object({ refund_status: z.string() });

/** What a pack, dispatch or delivery answers: the order's state and version now. */
export const movedSchema = z.object({ status: z.string(), version: z.number(), invoice_number: z.string().optional() });

/** Batch day (13b-4): what happened to each order packed together, packed or refused and why. */
export const packManySchema = z.object({
  orders: z.array(
    z.object({
      id: z.string(),
      packed: z.boolean(),
      version: z.number().optional(),
      invoice_number: z.string().optional(),
      code: z.string().optional(),
      message: z.string().optional(),
    }),
  ),
});
export type PackManyResult = z.infer<typeof packManySchema>["orders"][number];

/** Batch day (13b-4c): each order a Shiprocket file or pasted list names, with its tracking number, matched or why not. */
export const trackingMatchSchema = z.object({
  orders: z.array(z.object({ number: z.string(), id: z.string().optional(), version: z.number().optional(), tracking: z.string(), ok: z.boolean(), message: z.string().optional() })),
});
export type TrackingMatch = z.infer<typeof trackingMatchSchema>["orders"][number];

/** Batch day (13b-4c): what happened to each order dispatched together. */
export const dispatchManySchema = z.object({ orders: z.array(z.object({ id: z.string(), dispatched: z.boolean(), message: z.string().optional() })) });

/** Batch day (5a3): one round of booking with Shiprocket: each order tried, those left for the next round, and why
 * the round stopped when Shiprocket cannot book any more now. */
export const bookManySchema = z.object({
  orders: z.array(z.object({ id: z.string(), booked: z.boolean(), code: z.string().optional(), message: z.string().optional() })),
  left: z.array(z.string()),
  stopped: z.string().optional(),
});
export type BookManyResult = z.infer<typeof bookManySchema>["orders"][number];

/** How many orders are in each state, for the tabs. */
export const countsSchema = z.record(z.string(), z.number());

/** Today's order figures (S9a-4), for the dashboard and MCP. The amounts are null for a person who may not see money. */
export const todaySchema = z.object({
  orders: z.number(),
  money_paise: z.number().nullable(),
  month_paise: z.number().nullable(),
  to_pack: z.number(),
  oldest_wait_days: z.number(),
  late: z.number(),
  on_road_long: z.number(),
  road_days: z.number(),
  refunds: z.number(),
  refunds_paise: z.number().nullable(),
});
export type OrdersToday = z.infer<typeof todaySchema>;

/** What hold, release and a note answer. */
export const doneSchema = z.record(z.string(), z.boolean());

/** A return or exchange answered (5b2): its new step. */
export const answeredSchema = z.object({ state: z.string() });

/** What settling a return says (5b5): the request's step, the refund, the exchange order and the credit note. */
export const returnSettledSchema = z.object({ state: z.string(), refund_paise: z.number(), refund: text, exchange_number: text, credit_note: text });

/** The couriers that take a packed order's parcel (5a2), Shiprocket's pick by id, the wallet when it could be read, and
 * why booking is refused here (a local run with the real Shiprocket). */
export const courierChoiceSchema = z.object({
  list: z.array(z.object({ id: z.number(), name: z.string(), days: z.number(), rating: z.number(), rate_paise: z.number() })).nullish().transform((v) => v ?? []),
  recommended: z.number(),
  wallet_paise: z.number().nullish().transform((v) => v ?? null),
  refused: z.string().default(""),
});
export type CourierChoice = z.infer<typeof courierChoiceSchema>;

/** What a return pickup came to (5b3): the courier, its tracking number, the day and why the pickup was not booked. */
export const returnPickupSchema = z.object({ courier: z.string(), tracking: z.string(), pickup_on: z.string(), pickup_error: z.string() });

/** A returned piece checked in (5b4): the request's step and how many of the line are still to check. */
export const returnCheckedSchema = z.object({ state: z.string(), left: z.number() });

/** The pieces a scanned barcode found still to check, the oldest request first (5b4). */
export const returnPiecesSchema = z.object({
  items: z
    .array(
      z.object({
        order_id: z.string(),
        order_number: z.string(),
        number: z.string(),
        line: z.string(),
        name: z.string(),
        size: text,
        colour: text,
        left: z.number(),
      }),
    )
    .nullish()
    .transform((v) => v ?? []),
});
export type ReturnPieceMatch = z.infer<typeof returnPiecesSchema>["items"][number];
