import { z } from "zod";

/** The shapes the people and list routes answer with (backend internal/people). */

const text = z.string().nullish().transform((v) => v ?? "");
const when = z.string().nullish().transform((v) => v ?? null);

export const joinSchema = z.object({
  kind: z.enum(["product", "collection"]),
  id: z.string(),
  name: z.string(),
  slug: text,
  joined_at: z.string(),
  told_at: when,
});
export type Join = z.infer<typeof joinSchema>;

export const personSchema = z.object({
  id: z.string(),
  phone: text,
  email: text,
  contact_ok: z.boolean().default(false),
  joined_at: z.string(),
  source: text,
  city: text,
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

export const personDetailSchema = z.object({ person: personSchema, visits: z.array(personVisitSchema).default([]) });

export const listRowSchema = z.object({
  kind: z.enum(["product", "collection"]),
  id: z.string(),
  name: z.string(),
  slug: text,
  people: z.number(),
  agreed: z.number(),
  today: z.number(),
  week: z.number(),
  untold: z.number(),
  last_told_at: when,
});
export type ListRow = z.infer<typeof listRowSchema>;

export const listsSchema = z.object({ lists: z.array(listRowSchema) });

export const daysSchema = z.object({ name: z.string(), total: z.number(), days: z.array(z.object({ day: z.string(), joins: z.number() })) });
export type Days = z.infer<typeof daysSchema>;

export const toldSchema = z.object({ marked: z.number() });

export const ofVisitSchema = z.object({ person_id: z.string().nullable() });
