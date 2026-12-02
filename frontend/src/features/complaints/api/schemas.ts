import { z } from "zod";

/** Complaints, Help with this order (S10a1-3), as the API sends them. */

const text = z.string().nullish().transform((v) => v ?? "");
const when = z.string().nullish().transform((v) => v ?? null);

export const ticketRowSchema = z.object({
  id: z.string(),
  number: z.string(),
  topic: z.string(),
  state: z.enum(["open", "answered", "closed"]),
  opened_at: z.string(),
  closed_at: when,
  order_id: z.string(),
  order_number: z.string(),
  shopper: text,
  is_test: z.boolean(),
  // The shopper wrote last, so the team owes an answer.
  waiting: z.boolean(),
  // IST calendar days open (to the close once closed) and the month's clock: green, amber at 3 weeks, red at 4.
  days: z.number(),
  clock: z.enum(["green", "amber", "red", "closed"]),
});
export type TicketRow = z.infer<typeof ticketRowSchema>;

export const ticketPageSchema = z.object({ items: z.array(ticketRowSchema), total: z.number(), page: z.number(), size: z.number() });

export const ticketCountsSchema = z.object({ open: z.number(), amber: z.number(), red: z.number(), closed: z.number() });
export type TicketCounts = z.infer<typeof ticketCountsSchema>;

export const ticketDetailSchema = ticketRowSchema.extend({
  outcome: text,
  email: text,
  due_by: z.string(),
  messages: z.array(z.object({ author: z.enum(["shopper", "team", "note"]), body: z.string(), at: z.string(), by: text })),
});
export type TicketDetail = z.infer<typeof ticketDetailSchema>;

export const doneSchema = z.object({ done: z.boolean() });

/** What the shopper said happened, in words. */
export const TOPIC_WORDS: Record<string, string> = {
  not_arrived: "Not arrived",
  damaged: "Damaged or wrong piece",
  size: "Size exchange",
  cancel_change: "Cancel or change",
  other: "Something else",
};

/** How a ticket stands, for the team. */
export function ticketStateText(t: Pick<TicketRow, "state" | "waiting">): string {
  if (t.state === "closed") return "Closed";
  return t.waiting ? "Waiting for us" : "Answered";
}

/** The month's clock in words: "Day 3", "Day 22, past three weeks", "Day 29, past four weeks". */
export function clockText(t: Pick<TicketRow, "days" | "clock">): string {
  if (t.clock === "closed") return `Closed on day ${t.days}`;
  if (t.clock === "red") return `Day ${t.days}, past four weeks`;
  if (t.clock === "amber") return `Day ${t.days}, past three weeks`;
  return `Day ${t.days}`;
}
