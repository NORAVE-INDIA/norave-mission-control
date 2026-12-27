import { z } from "zod";

/** The shapes the people and list routes answer with (backend internal/people). */

const text = z.string().nullish().transform((v) => v ?? "");
const when = z.string().nullish().transform((v) => v ?? null);

export const joinSchema = z.object({
  // variant: one sold out size, named as the piece and its size (G3).
  kind: z.enum(["product", "collection", "variant"]),
  id: z.string(),
  name: z.string(),
  slug: text,
  joined_at: z.string(),
  told_at: when,
});
export type Join = z.infer<typeof joinSchema>;

/** The account in the list: when they signed up, whether they use Google, whether sign in is blocked (S8b-4). */
export const accountBriefSchema = z.object({ signed_up_at: z.string(), google: z.boolean(), blocked: z.boolean() });
export type AccountBrief = z.infer<typeof accountBriefSchema>;

export const personSchema = z.object({
  id: z.string(),
  name: text,
  account: accountBriefSchema.nullish().transform((v) => v ?? null),
  phone: text,
  email: text,
  contact_ok: z.boolean().default(false),
  joined_at: z.string(),
  source: text,
  city: text,
  /** The page they signed up for every new batch on ("home"), or empty. */
  signup_page: text,
  lists: z.array(joinSchema).default([]),
});
export type Person = z.infer<typeof personSchema>;

export const personListSchema = z.object({ people: z.array(personSchema), total: z.number() });

export const personVisitSchema = z.object({
  id: z.string(),
  started_at: z.string(),
  last_at: z.string(),
  source: text,
  city: text,
  device: text,
  landing_path: text,
  pages: z.number().default(0),
});
export type PersonVisit = z.infer<typeof personVisitSchema>;

export const deviceSchema = z.object({ id: z.string(), name: z.string(), signed_in_at: z.string(), last_seen_at: z.string() });
export type Device = z.infer<typeof deviceSchema>;

/** One piece in an account's bag; price_paise is null when it is no longer on the store. */
export const bagLineSchema = z.object({ name: z.string(), size: text, colour: text, quantity: z.number(), price_paise: z.number().nullable() });
export type BagLine = z.infer<typeof bagLineSchema>;

/** The account part of a person's sheet. last_method is how they last got in; "" when no sign in is recorded. */
export const accountSchema = z.object({
  signed_up_at: z.string(),
  last_sign_in_at: when,
  last_method: z.enum(["google", "email_code", "password", ""]).catch(""),
  google: z.boolean(),
  password_set_at: when,
  blocked_at: when,
  terms_accepted_at: when,
  contact_ok_at: when,
  photo_url: text,
  // What they told the store's welcome (onboarding), every part optional: 0 or "" when not given.
  about: z
    .object({ birth_day: z.number().int().catch(0), birth_month: z.number().int().catch(0), age_range: text, gender: text, picture: text })
    .catch({ birth_day: 0, birth_month: 0, age_range: "", gender: "", picture: "" }),
  devices: z.array(deviceSchema).default([]),
  bag: z
    .object({
      pieces: z.number(),
      value_paise: z.number(),
      updated_at: z.string(),
      lines: z.array(bagLineSchema).default([]),
    })
    .nullish()
    .transform((v) => v ?? null),
});
export type Account = z.infer<typeof accountSchema>;

/** How active a person is on the store, over the visits linked to them. */
export const activitySchema = z.object({
  visits: z.number().default(0),
  last_seen_at: when,
  pages: z.number().default(0),
  products: z.array(z.object({ name: z.string(), slug: text, visits: z.number(), last_at: z.string() })).default([]),
});
export type Activity = z.infer<typeof activitySchema>;

/** A person's paid orders (S9a-4e). Amounts are null for people who do not see money. */
export const personOrdersSchema = z.object({
  count: z.number().default(0),
  spent_paise: z.number().nullish().transform((v) => v ?? null),
  recent: z
    .array(z.object({ id: z.string(), number: z.string(), status: z.string(), test: z.boolean().default(false), total_paise: z.number().nullish().transform((v) => v ?? null), paid_at: z.string(), return_state: z.string().default(""), return_exchange: z.boolean().default(false) }))
    .default([]),
});
export type PersonOrders = z.infer<typeof personOrdersSchema>;

/** What a person chose to hear about and their choice record, newest first (Phase 6a). Read only. */
export const choicesSchema = z.object({
  new_batches: z.boolean().default(false),
  new_batches_at: when,
  offers: z.boolean().default(false),
  offers_at: when,
  // Review requests (8d): on until the shopper says no.
  reviews: z.boolean().default(true),
  reviews_at: when,
  history: z
    .array(
      z.object({
        id: z.string(),
        channel: z.enum(["new_batches", "offers", "list", "reviews", "birthday"]),
        yes: z.boolean(),
        place: z.enum(["account", "welcome", "notify", "signup", "email", "order"]),
        words: z.string(),
        list_name: text,
        at: z.string(),
      }),
    )
    .default([]),
});
export type Choices = z.infer<typeof choicesSchema>;

/** A person's complaints (Phase 6c), newest first; null for a role that may not look at complaints. */
export const personTicketSchema = z.object({
  id: z.string(),
  number: text,
  topic: text,
  state: text,
  opened_at: z.string(),
  order_number: text,
});
export type PersonTicket = z.infer<typeof personTicketSchema>;

export const personDetailSchema = z.object({
  person: personSchema,
  contact_ok_at: when,
  account: accountSchema.nullish().transform((v) => v ?? null),
  activity: activitySchema.default({ visits: 0, last_seen_at: null, pages: 0, products: [] }),
  visits: z.array(personVisitSchema).default([]),
  orders: personOrdersSchema.default({ count: 0, spent_paise: null, recent: [] }),
  choices: choicesSchema.default({ new_batches: false, new_batches_at: null, offers: false, offers_at: null, reviews: true, reviews_at: null, history: [] }),
  complaints: z.array(personTicketSchema).nullish().transform((v) => v ?? null),
});

/** What a merge moved into the account (Phase 6b). */
export const mergedSchema = z.object({
  into: z.string(),
  lists_moved: z.number(),
  lists_joined: z.number(),
  visitors: z.number(),
  choices: z.number(),
  phone_moved: z.boolean(),
});
export type Merged = z.infer<typeof mergedSchema>;

export const accountCountsSchema = z.object({ total: z.number(), today: z.number() });

export const signedOutSchema = z.object({ devices: z.number() });

export const listRowSchema = z.object({
  kind: z.enum(["product", "collection", "variant", "batch"]),
  id: z.string(),
  name: z.string(),
  slug: text,
  people: z.number(),
  agreed: z.number(),
  today: z.number(),
  week: z.number(),
  untold: z.number(),
  by_phone: z.number().catch(0),
  last_told_at: when,
});
export type ListRow = z.infer<typeof listRowSchema>;

export const listsSchema = z.object({ lists: z.array(listRowSchema) });

export const daysSchema = z.object({ name: z.string(), total: z.number(), days: z.array(z.object({ day: z.string(), joins: z.number() })) });
export type Days = z.infer<typeof daysSchema>;

export const toldSchema = z.object({ marked: z.number() });

export const ofVisitSchema = z.object({ person_id: z.string().nullable() });
