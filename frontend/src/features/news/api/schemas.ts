import { z } from "zod";

/** Blinking Dot (S10a1-4): one person's news, as GET /v1/news sends it. */

export const newsItemSchema = z.object({
  kind: z.string(),
  key: z.string(),
  /** The menu tab it lights, for example /orders. */
  tab: z.string(),
  /** The row in that tab's list (an order, a ticket). */
  row: z.string(),
  /** The part inside the row's sheet, "" for the row itself. */
  part: z.string(),
  line: z.string(),
  /** Waits on us, often with a clock: the danger colour and a ring. */
  loud: z.boolean(),
  at: z.string(),
});
export type NewsItem = z.infer<typeof newsItemSchema>;

export const newsFeedSchema = z.object({
  items: z.array(newsItemSchema),
  /** When this person last looked at each tab's list. */
  looked: z.record(z.string(), z.string()),
});
export type NewsFeed = z.infer<typeof newsFeedSchema>;

export const okSchema = z.object({ ok: z.boolean() });
export const seenAllSchema = z.object({ seen: z.number() });
