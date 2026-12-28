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

/** The notice that asks to count visits (S7c). Empty words mean the store's own defaults. */
export const noticeSchema = z.object({ text: z.string().default(""), allow: z.string().default(""), day: z.string().default("") });
export type Notice = z.infer<typeof noticeSchema>;

/** The Notify me words (S7e), and the same three for a sold out size (G3). Empty words mean the store's own defaults. */
const word = z.string().default("");
export const notifySchema = z.object({ button: word, line: word, done: word, size_button: word, size_line: word, size_done: word });
export type Notify = z.infer<typeof notifySchema>;

/** The checkout words: the line under the title, the three reassurances beside Pay and the closing line. Empty
 * words mean the store's own defaults. */
export const checkoutSchema = z.object({
  lede: word,
  note1_title: word,
  note1_line: word,
  note2_title: word,
  note2_line: word,
  note3_title: word,
  note3_line: word,
  pay_line: word,
  gift_line: word,
  closing: word,
});
export type Checkout = z.infer<typeof checkoutSchema>;

/** The menu across the top of the store (S6f). A link that is off waits for its page to be on the store. */
export const navSchema = z.array(z.object({ label: z.string(), href: z.string(), on: z.boolean() })).default([]);

/** The store's name and the line under its wordmark (S6f). */
export const brandSchema = z.object({ name: z.string().default(""), tagline: z.string().default("") });

/** Customer care (S6f) and the questions with their answers (G4), shown on the store's contact page. */
export const contactSchema = z.object({
  email: z.string().default(""),
  phone: z.string().default(""),
  hours: z.string().default(""),
  questions: z.array(z.object({ question: z.string(), answer: z.string() })).default([]),
});

/** The store's heading and body fonts (S6f), by key from the bundled set (lib/fonts.ts). */
export const fontsSchema = z.object({ heading: z.string().default("house"), body: z.string().default("inter") });

/** The store's greys (S6f), by key from the fixed set (lib/greys.ts), and the new store's highlight (Phase 19b). */
export const themeSchema = z.object({ greys: z.string().default("neutral"), accent: z.enum(["red", "ink"]).catch("red") });

/** Which store people see (Phase 19a): today's, the new one on team devices, or the new one for everyone. */
export const designSchema = z.enum(["current", "team", "everyone"]).catch("current");
export type Design = z.infer<typeof designSchema>;

/** The new store's frame words (Phase 19c). Empty words mean the store's own defaults. */
export const frameSchema = z.object({
  dock_home: z.string().default(""),
  dock_offers: z.string().default(""),
  dock_bag: z.string().default(""),
  search_label: z.string().default(""),
  search_placeholder: z.string().default(""),
  promise_1: z.string().default(""),
  promise_2: z.string().default(""),
  promise_3: z.string().default(""),
  promise_4: z.string().default(""),
  code_arrived: z.string().default(""),
  // The note on a piece (store issue #2), read by both stores. The store fills in {count} and {date}.
  stock_low: z.string().default(""),
  stock_left: z.string().default(""),
  offer_ends: z.string().default(""),
  // The new store's product page, its Delivery and returns tab (19f2): four lines, then the words before the links.
  delivery_1: z.string().default(""),
  delivery_2: z.string().default(""),
  delivery_3: z.string().default(""),
  delivery_4: z.string().default(""),
  delivery_read: z.string().default(""),
  preorder_promise: z.string().default(""),
  journal_intro: z.string().default(""),
  // The other names shoppers use, read by the store's search (G1): "hat: topi, cap; wallet: purse".
  search_names: z.string().default(""),
});
export type Frame = z.infer<typeof frameSchema>;

/** The Home Screen app card: whether the store offers it, and its words by key. Empty words mean the store's own. */
export const appSchema = z.object({ on: z.boolean().default(false), words: z.record(z.string(), z.string()).nullish().transform((w) => w ?? {}) });
export type App = z.infer<typeof appSchema>;

/** The store's Christmas and New Year look (FESTIVE-WINDOW-PLAN.md W2), as the server keeps it (backend internal/site/season.go). */
const seasonDatesSchema = z.object({ from: z.string().default(""), to: z.string().default("") }).default({ from: "", to: "" });
const seasonWordsSchema = z.object({ headline: z.string().default(""), line: z.string().default(""), button: z.string().default(""), closing: z.string().default(""), ribbon: z.string().default("") }).default({ headline: "", line: "", button: "", closing: "", ribbon: "" });
const seasonWordSetSchema = z.object({ christmas: seasonWordsSchema, new_year: seasonWordsSchema });
export const seasonSchema = z.object({
  look: z.enum(["off", "christmas", "new_year", "dates"]).catch("off"),
  christmas: seasonDatesSchema,
  new_year: seasonDatesSchema,
  strength: z.enum(["full", "quiet"]).catch("full"),
  where: z.object({ home: z.boolean().default(true), rail: z.boolean().default(true), product: z.boolean().default(true), buttons: z.boolean().default(true), header: z.boolean().default(true) }).default({ home: true, rail: true, product: true, buttons: true, header: true }),
  ledge: z.string().default(""),
  midnight: z.object({ on: z.boolean().default(true), product: z.string().default("") }).default({ on: true, product: "" }),
  evening: z.boolean().default(true),
  words: seasonWordSetSchema.default(seasonWordSetSchema.parse({})),
  /** Keeps the look off the women's side, which has its own words. */
  men_only: z.boolean().default(false),
  words_women: seasonWordSetSchema.default(seasonWordSetSchema.parse({})),
});
export type Season = z.infer<typeof seasonSchema>;

/** The women's side of the store (WOMENS-STORE-PLAN.md H2), as the server keeps it (backend internal/site/women.go): who
 * sees it, whether its colours move, its own menu and its words in search results. */
const womenWordsSchema = z.object({ nav: navSchema, title: z.string().default(""), description: z.string().default("") });
export const womenSchema = womenWordsSchema.extend({ state: z.enum(["off", "team", "everyone"]).catch("off"), wall: z.enum(["moving", "still"]).catch("moving") });
export type Women = z.infer<typeof womenSchema>;

/** The words of every customer email (S6f), as a customer would get them, and the list of emails with their details. */
export const emailTemplateSchema = z.object({ subject: z.string(), body: z.string() });
export const emailKindSchema = z.object({
  key: z.string(),
  title: z.string(),
  when: z.string(),
  default_subject: z.string(),
  default_body: z.string(),
  placeholders: z.array(z.object({ name: z.string(), label: z.string(), required: z.boolean().default(false) })).default([]),
});
export type EmailKind = z.infer<typeof emailKindSchema>;

/** What the preview and the test email answer. */
export const emailPreviewSchema = z.object({ subject: z.string(), html: z.string(), text: z.string() });
export const emailTestSchema = z.object({ sent_to: z.string() });

/** The store's search and link preview defaults (S6f): plain text, never Markdown. */
export const seoSchema = z.object({
  title: z.string().default(""),
  title_template: z.string().default(""),
  description: z.string().default(""),
  /** Crawlers that train AI models are kept out. Off (allowed) by default. */
  ai_training_off: z.boolean().default(false),
  /** The product feed Google Merchant Center fetches is taken down. Off (feed on) by default. */
  feed_off: z.boolean().default(false),
});

/** Whether shoppers see the store, an opening soon page or a back shortly page (S6f). */
export const modeSchema = z.object({ state: z.string().default("open"), title: z.string().default(""), body: z.string().default("") });

/** Old store addresses and where they now lead (S6f). */
export const redirectsSchema = z.array(z.object({ from: z.string(), to: z.string() })).default([]);

/** One block of a page (S6f page builder). Which fields are used depends on its type. `image` is the public address the server baked in. */
export const sectionSchema = z.object({
  id: z.string(),
  type: z.string(),
  hidden: z.boolean().default(false),
  eyebrow: z.string().nullish(),
  headline: z.string().nullish(),
  heading: z.string().nullish(),
  body: z.string().nullish(),
  cta: z.object({ label: z.string(), href: z.string() }).nullish(),
  hat: z.boolean().nullish(),
  product_slug: z.string().nullish(),
  asset_id: z.string().nullish(),
  image: z.string().nullish(),
  alt: z.string().nullish(),
  focus: z.object({ x: z.number(), y: z.number() }).nullish(),
  caption: z.string().nullish(),
  align: z.string().nullish(),
  layout: z.string().nullish(),
  count: z.number().int().nullish(),
  view_all: z.string().nullish(),
  button_label: z.string().nullish(),
  offers: z.boolean().nullish(),
  offers_label: z.string().nullish(),
  updated: z.string().nullish(),
});
export type SectionDoc = z.infer<typeof sectionSchema>;

export const pageSchema = z.object({
  id: z.string(),
  slug: z.string(),
  title: z.string().default(""),
  hidden: z.boolean().default(false),
  seo: z.object({ title: z.string().default(""), description: z.string().default("") }).default({ title: "", description: "" }),
  sections: z.array(sectionSchema).default([]),
  /** The Journal part (R5): only a page that is or was a story has it. An empty side is both Journals. */
  story: z.object({ on: z.boolean().default(false), date: z.string().default(""), excerpt: z.string().default(""), cover: sectionSchema, side: z.enum(["", "men", "women"]).catch("").default("") }).optional(),
});
export type PageDoc = z.infer<typeof pageSchema>;

/** The front pages' sections and the content pages. No home sections means the store shows the older home text, and no
 * women's ones its usual women's front page. */
const frontSchema = z.object({ sections: z.array(sectionSchema).default([]) }).default({ sections: [] });
export const pagesSchema = z.object({
  home: frontSchema,
  women: frontSchema,
  list: z.array(pageSchema).default([]),
});
export type PagesDoc = z.infer<typeof pagesSchema>;

/** Site content's default words from the server (Phase D, Dc): what Restore default puts back, and the faint words in
 * boxes where empty means the store's own words. */
export const siteDefaultsSchema = z.object({
  /** The closed page's words by store mode (coming_soon, maintenance). */
  mode: z.record(z.string(), z.object({ title: z.string(), body: z.string() })).default({}),
  brand: z.object({ name: z.string(), tagline: z.string() }),
  announcement: z.string(),
  notice: z.object({ text: z.string(), allow: z.string(), day: z.string() }),
  notify: notifySchema,
  checkout: z.object({
    lede: z.string(), note1_title: z.string(), note1_line: z.string(), note2_title: z.string(), note2_line: z.string(),
    note3_title: z.string(), note3_line: z.string(), pay_line: z.string(), gift_line: z.string(), closing: z.string(),
  }),
  home: z.object({ eyebrow: z.string(), headline: z.string(), body: z.string() }),
  frame: frameSchema.optional(),
  contact: contactSchema.pick({ questions: true }).optional(),
  app: appSchema.optional(),
  season: seasonWordSetSchema.optional(),
  season_women: seasonWordSetSchema.optional(),
  women: womenWordsSchema.optional(),
  footer: z.object({ note: z.string() }),
  seo: z.object({ title: z.string(), title_template: z.string(), description: z.string() }),
});
export type SiteDefaults = z.infer<typeof siteDefaultsSchema>;

export const siteSchema = z.object({
  home: homeSchema,
  nav: navSchema,
  footer: footerSchema.default({ note: "", social: [], columns: [] }),
  announcement: announcementSchema.default({ text: "", href: "", on: false }),
  notice: noticeSchema.default({ text: "", allow: "", day: "" }),
  notify: notifySchema.default({ button: "", line: "", done: "", size_button: "", size_line: "", size_done: "" }),
  checkout: checkoutSchema.default(checkoutSchema.parse({})),
  brand: brandSchema.default({ name: "", tagline: "" }),
  redirects: redirectsSchema,
  mode: modeSchema.default({ state: "open", title: "", body: "" }),
  seo: seoSchema.default({ title: "", title_template: "", description: "", ai_training_off: false, feed_off: false }),
  fonts: fontsSchema.default({ heading: "house", body: "inter" }),
  theme: themeSchema.default({ greys: "neutral", accent: "red" }),
  design: designSchema.default("current"),
  frame: frameSchema.default(frameSchema.parse({})),
  app: appSchema.default({ on: false, words: {} }),
  season: seasonSchema.default(seasonSchema.parse({})),
  women: womenSchema.default(womenSchema.parse({})),
  /** How many pieces on the store are for women or everyone. */
  women_pieces: z.number().default(0),
  emails: z.record(z.string(), emailTemplateSchema).default({}),
  email_kinds: z.array(emailKindSchema).default([]),
  pages: pagesSchema.default(pagesSchema.parse({})),
  contact: contactSchema.default({ email: "", phone: "", hours: "", questions: [] }),
  draft_revision: z.number().nullish(),
  published_version: z.number().nullish(),
  published_at: z.string().nullish(),
  has_unpublished_changes: z.boolean().default(false),
  readiness: z.array(readinessItemSchema).default([]),
  can_edit: z.boolean().default(false),
  can_publish: z.boolean().default(false),
  defaults: siteDefaultsSchema.optional(),
});
export type Site = z.infer<typeof siteSchema>;

/** One store page a link can lead to (GET /v1/site/links): the link picker lists these instead of asking for an address. */
export const linkTargetSchema = z.object({
  kind: z.enum(["page", "content", "category", "product"]),
  label: z.string(),
  href: z.string(),
  thumb_url: z.string().nullish(),
});
export type LinkTarget = z.infer<typeof linkTargetSchema>;
export const linkTargetsSchema = z.object({ items: z.array(linkTargetSchema) });
