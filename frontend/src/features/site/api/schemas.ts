import { z } from "zod";

import { readinessItemSchema } from "@/features/publish/api/schemas";

/** The home text and photograph as the editor API sends them. */

export const heroSchema = z.object({
  asset_id: z.string(),
  url: z.string().nullish(),
  alt: z.string().nullish(),
  focus: z.object({ x: z.number(), y: z.number() }).default({ x: 50, y: 50 }),
});
export type Hero = z.infer<typeof heroSchema>;

export const homeSchema = z.object({
  eyebrow: z.string().nullish(),
  headline: z.string().nullish(),
  body: z.string().nullish(),
  cta: z.object({ label: z.string(), href: z.string() }).nullish(),
  hero: heroSchema.nullish(),
});
export type Home = z.infer<typeof homeSchema>;

/** The footer (S6f). A link that is off waits for its page to be on the store. */
export const footerSchema = z.object({
  note: z.string().default(""),
  social: z.array(z.object({ network: z.string(), href: z.string() })).default([]),
  columns: z.array(z.object({ title: z.string(), links: z.array(z.object({ label: z.string(), href: z.string(), on: z.boolean() })).default([]) })).default([]),
});
export type Footer = z.infer<typeof footerSchema>;

/** The announcement bar (S6f). Off keeps its words for later. */
export const announcementSchema = z.object({ text: z.string().default(""), href: z.string().default(""), on: z.boolean().default(false) });
export type Announcement = z.infer<typeof announcementSchema>;

/** The menu across the top of the store (S6f). A link that is off waits for its page to be on the store. */
export const navSchema = z.array(z.object({ label: z.string(), href: z.string(), on: z.boolean() })).default([]);

export const siteSchema = z.object({
  home: homeSchema,
  nav: navSchema,
  footer: footerSchema.default({ note: "", social: [], columns: [] }),
  announcement: announcementSchema.default({ text: "", href: "", on: false }),
  draft_revision: z.number().nullish(),
  published_version: z.number().nullish(),
  published_at: z.string().nullish(),
  has_unpublished_changes: z.boolean().default(false),
  readiness: z.array(readinessItemSchema).default([]),
  can_edit: z.boolean().default(false),
  can_publish: z.boolean().default(false),
});
export type Site = z.infer<typeof siteSchema>;
