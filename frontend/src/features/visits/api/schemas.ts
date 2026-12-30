import { z } from "zod";

/** The shapes the visits routes answer with (backend internal/analytics). */

const text = z.string().nullish().transform((v) => v ?? "");

export const visitSchema = z.object({
  id: z.string(),
  started_at: z.string(),
  last_at: z.string(),
  source: text,
  campaign: text,
  city: text,
  region: text,
  device: text,
  landing_path: text,
  last_path: text,
  pages: z.number().default(0),
  returning_visitor: z.boolean().default(false),
  // The server sends whether the shopper allowed their device to be remembered, as true or false.
  consent: z.boolean().default(false),
  seconds: z.number().default(0),
  // Which side of the store it opened (H7b): men, women, both, or "" for neither.
  side: text,
});
export type Visit = z.infer<typeof visitSchema>;

export const feedItemSchema = z.object({ at: z.string(), visit_id: z.string(), text: z.string() });
export type FeedItem = z.infer<typeof feedItemSchema>;

export const liveSchema = z.object({ now: z.number(), visits: z.array(visitSchema), feed: z.array(feedItemSchema) });

export const visitListSchema = z.object({ visits: z.array(visitSchema), total: z.number() });

export const visitEventSchema = z.object({ at: z.string(), name: z.string(), text: z.string() });
export type VisitEvent = z.infer<typeof visitEventSchema>;

export const visitDetailSchema = z.object({ visit: visitSchema, events: z.array(visitEventSchema) });

export const funnelStepSchema = z.object({ key: z.string(), label: z.string(), count: z.number() });
export type FunnelStep = z.infer<typeof funnelStepSchema>;

export const collectionRowSchema = z.object({ slug: z.string(), name: z.string(), visits: z.number(), products: z.number(), sizes: z.number() });
export type CollectionRow = z.infer<typeof collectionRowSchema>;

export const funnelSchema = z.object({ steps: z.array(funnelStepSchema), collections: z.array(collectionRowSchema).default([]) });

export const teamLinkSchema = z.object({ url: z.string() });

/* Demand board (backend internal/analytics, S7f). Numbers default to 0 where the server may send none. */

const count = z.number().nullish().transform((v) => v ?? 0);
const topProductSchema = z.object({ slug: z.string(), name: z.string(), visits: count }).nullish().transform((v) => v ?? null);
export type TopProduct = NonNullable<z.infer<typeof topProductSchema>>;

export const demandCollectionSchema = z.object({ id: z.string(), slug: z.string(), name: z.string(), pieces: count, visits: count, product_visits: count, seconds: count, joins: count, thumb_url: z.string().nullish() });
export type DemandCollection = z.infer<typeof demandCollectionSchema>;

export const demandProductSchema = z.object({ id: z.string(), slug: z.string(), name: z.string(), sell_state: text, visits: count, seconds: count, sizes: count, joins: count, bag_adds: count, wanted: count, reserved: count, paid: count, saved: count, reviews: count, stars: z.number().nullable().catch(null), thumb_url: z.string().nullish() });
export type DemandProduct = z.infer<typeof demandProductSchema>;

export const demandOptionSchema = z.object({ slug: z.string(), name: z.string(), kind: text, value: z.string(), visits: count, thumb_url: z.string().nullish() });
export type DemandOption = z.infer<typeof demandOptionSchema>;

/** One choice shoppers filtered a list by (19e), with the store's own query string for that choice. */
export const demandFilterSchema = z.object({ kind: text, label: z.string(), query: z.string(), visits: count });
export type DemandFilter = z.infer<typeof demandFilterSchema>;

export const demandSchema = z.object({
  threshold: z.number().default(100),
  totals: z.object({ visits: count, product_visits: count, joins: count }),
  collections: z.array(demandCollectionSchema).nullish().transform((v) => v ?? []),
  products: z.array(demandProductSchema).nullish().transform((v) => v ?? []),
  options: z.array(demandOptionSchema).nullish().transform((v) => v ?? []),
  filters: z.array(demandFilterSchema).nullish().transform((v) => v ?? []),
});

export const audienceRowSchema = z.object({ key: z.union([z.string(), z.number()]).transform(String), label: z.string(), visits: count, product_visits: count, joins: count, top_product: topProductSchema });
export type AudienceRow = z.infer<typeof audienceRowSchema>;

export const audienceSchema = z.object({ by: text, threshold: z.number().default(100), rows: z.array(audienceRowSchema).nullish().transform((v) => v ?? []) });

export const todaySchema = z.object({ live: count, visitors: count, joins: count, top_product: topProductSchema });

/** The charts' series: the last hour by minute, every day of a range, and the week by hour (all gaps sent as zero). */
export const minutesSchema = z.object({
  minutes: z.array(z.object({ at: z.string(), visits: count })).nullish().transform((v) => v ?? []),
});
export type MinutePoint = z.infer<typeof minutesSchema>["minutes"][number];

export const daysSchema = z.object({
  days: z.array(z.object({ day: z.string(), visits: count, product_visits: count, joins: count, men: count, women: count })).nullish().transform((v) => v ?? []),
});
export type DayPoint = z.infer<typeof daysSchema>["days"][number];

const seasonDaysSchema = z.object({ from: z.string(), to: z.string(), days: count, visits: count, products: count, bags: count });
/** A run of whole days and what visitors did in them, counted as Visitors and Funnel count. */
export type SeasonDays = z.infer<typeof seasonDaysSchema>;

/** What each festive look did (W6): its latest days beside the days before the season (null when nobody had come yet), and midnight. */
export const seasonResultSchema = z.object({
  looks: z.array(seasonDaysSchema.extend({ look: z.enum(["christmas", "new_year"]), running: z.boolean(), before: seasonDaysSchema.nullable() })),
  midnight: z.object({ from: z.string(), to: z.string(), seen: count, skipped: count }).nullable(),
  days: z.array(z.object({ day: z.string(), look: z.enum(["", "christmas", "new_year"]), visits: count })),
});
export type SeasonResult = z.infer<typeof seasonResultSchema>;

export const heatSchema = z.object({
  max: count,
  cells: z.array(z.object({ weekday: z.number(), hour: z.number(), visits: count })).nullish().transform((v) => v ?? []),
});
export type HeatCell = z.infer<typeof heatSchema>["cells"][number];

const googleRowSchema = z.object({ key: z.string(), name: z.string(), clicks: count, shown: count, place: count });
/** One search people typed into Google, or one page Google showed (its store path, or its address when elsewhere). */
export type GoogleRow = z.infer<typeof googleRowSchema>;

/** What Google Search Console says about the store (R8b). `since` is the first day Google showed the store ("" when never), `through` the last one it has settled ("" before the first read). */
export const googleSearchSchema = z.object({
  connected: z.boolean(),
  since: text,
  through: text,
  problem: text,
  clicks: count,
  shown: count,
  place: count,
  by_name: count,
  by_need: count,
  private: count,
  days: z.array(z.object({ day: z.string(), clicks: count, shown: count, ai_shown: z.number().nullable() })).nullish().transform((v) => v ?? []),
  searches: z.array(googleRowSchema).nullish().transform((v) => v ?? []),
  pages: z.array(googleRowSchema).nullish().transform((v) => v ?? []),
});
export type GoogleSearch = z.infer<typeof googleSearchSchema>;

/** One piece in a bag left behind; price_paise is null when the piece is no longer on the store. */
export const bagPieceSchema = z.object({ name: z.string(), size: text, colour: text, quantity: count, price_paise: z.number().nullable() });
/**
 * A bag nobody changed for a day (S8a): when, where its last visit came from, its pieces and their value today.
 * signed_in: it belongs to an account (S8b-3). person_id comes only to roles that may see People.
 */
export const leftBagSchema = z.object({
  id: z.string(),
  updated_at: z.string(),
  signed_in: z.boolean().catch(false).default(false),
  person_id: z.string().nullish().transform((v) => v ?? null),
  source: text,
  city: text,
  device: text,
  pieces: count,
  value_paise: count,
  lines: z.array(bagPieceSchema),
});
export const bagsLeftSchema = z.object({ bags: z.array(leftBagSchema), page: count, size: count, count, pieces: count, value_paise: count });
export type LeftBag = z.infer<typeof leftBagSchema>;
export type BagsLeft = z.infer<typeof bagsLeftSchema>;
