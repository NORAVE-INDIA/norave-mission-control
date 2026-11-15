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
