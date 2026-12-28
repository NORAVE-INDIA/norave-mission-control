import type { App, Design, Frame, Season, Site, Women } from "../api/schemas";
import { trimApp, validateApp } from "./app-form";
import { toModeState, validateMode, type ModeValues } from "./mode-form";
import { trimSeason, validateSeason } from "./season-form";
import { sameWomen, toWomenBody, toWomenForm, validateWomen, type WomenValues } from "./women-form";

/**
 * The brand and contact form (S6f): the store's name and the line under it, its heading and body fonts, its title
 * and description in search results, customer care, and the contact page's questions. The same rules as the server (backend internal/site/brand.go), so mistakes show while typing. Errors are
 * keyed by the server's field names, so a refusal from the server lands on the same field.
 */

/** The longest new store frame word, as the server and the store keep it (backend internal/site/frame.go). */
export const FRAME_MAX = 40;
export const FRAME_KEYS = ["dock_home", "dock_offers", "dock_bag", "search_label", "search_placeholder", "promise_1", "promise_2", "promise_3", "promise_4", "code_arrived", "stock_low", "stock_left", "offer_ends", "delivery_1", "delivery_2", "delivery_3", "delivery_4", "delivery_read", "preorder_promise", "journal_intro", "search_names"] as const;
/** The whole sentences among the words, and their limits as the server checks them: the pre-order promise (U6) the Journal's line (R5) and the search's other names (G1). */
const SENTENCES: Partial<Record<(typeof FRAME_KEYS)[number], number>> = { preorder_promise: 120, journal_intro: 160, search_names: 600 };
export const isSentence = (k: (typeof FRAME_KEYS)[number]) => k in SENTENCES;
export const frameMax = (k: (typeof FRAME_KEYS)[number]) => SENTENCES[k] ?? FRAME_MAX;

/** The note words' blanks the store fills in, and what goes there (backend internal/site/frame.go frameBlanks). */
const FRAME_BLANKS = [
  ["stock_left", "{count}", "how many are left"],
  ["offer_ends", "{date}", "the day and time the offer ends"],
] as const;

export const BRAND_MAX = { name: 30, tagline: 40, hours: 80, seoTitle: 60, seoTemplate: 70, seoDescription: 160 } as const;

/** Where a page's own title goes in the title pattern. */
export const PAGE_PLACEHOLDER = "%s";

export type BrandValues = {
  name: string;
  tagline: string;
  email: string;
  phone: string;
  hours: string;
  /** The questions on the contact page, with their answers (G4). */
  questions: { question: string; answer: string }[];
  fonts: { heading: string; body: string };
  theme: { greys: string; accent: "red" | "ink" };
  /** Which store people see (Phase 19a); moved only by owners and admins. */
  design: Design;
  /** The new store's dock and search words (Phase 19c); empty means the store's own. */
  frame: Frame;
  /** The Home Screen app card: shown or hidden, and its words. */
  app: App;
  seo: { title: string; template: string; description: string; aiTrainingOff: boolean; feedOff: boolean };
  mode: ModeValues;
  /** The Christmas and New Year look; all but its words moved only by owners and admins. */
  season: Season;
  /** The women's side; who sees it and its colours moved only by owners and admins. */
  women: WomenValues;
};
export type BrandErrors = Record<string, string>;

export function toBrandForm(site: Site): BrandValues {
  const c = site.contact;
  return { name: site.brand.name, tagline: site.brand.tagline, email: c.email, phone: c.phone, hours: c.hours, questions: c.questions, fonts: { ...site.fonts }, theme: { greys: site.theme.greys, accent: site.theme.accent }, design: site.design, frame: { ...site.frame }, app: trimApp(site.app), seo: { title: site.seo.title, template: site.seo.title_template, description: site.seo.description, aiTrainingOff: site.seo.ai_training_off, feedOff: site.seo.feed_off }, mode: { state: toModeState(site.mode.state), title: site.mode.title, body: site.mode.body }, season: trimSeason(site.season), women: toWomenForm(site.women) };
}

const trimmed = (v: BrandValues): Omit<BrandValues, "women"> & { women: Women } => ({
  name: v.name.trim(),
  tagline: v.tagline.trim(),
  email: v.email.trim(),
  phone: v.phone.trim(),
  hours: v.hours.trim(),
  // An empty row is dropped, as the server drops it.
  questions: v.questions.map((q) => ({ question: q.question.trim(), answer: q.answer.trim() })).filter((q) => q.question || q.answer),
  fonts: { ...v.fonts },
  theme: { greys: v.theme.greys, accent: v.theme.accent },
  design: v.design,
  frame: Object.fromEntries(FRAME_KEYS.map((k) => [k, v.frame[k].trim()])) as Frame,
  app: trimApp(v.app),
  seo: { title: v.seo.title.trim(), template: v.seo.template.trim(), description: v.seo.description.trim(), aiTrainingOff: v.seo.aiTrainingOff, feedOff: v.seo.feedOff },
  mode: { state: v.mode.state, title: v.mode.title.trim(), body: v.mode.body.trim() },
  season: trimSeason(v.season),
  women: toWomenBody(v.women),
});

/** True when two forms say the same thing. Surrounding spaces do not count. */
export function sameBrand(a: BrandValues, b: BrandValues): boolean {
  return JSON.stringify(trimmed(a)) === JSON.stringify(trimmed(b));
}

const CONTROL = /[\u0000-\u001f\u007f]/;

/** Letters as the server counts them: an emoji is one, not two. */
export const letters = (v: string) => [...v.trim()].length;
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@.]+$/;

/** A phone number the server keeps: digits and spaces, an optional plus first, 8 to 15 digits. */
export function goodPhone(p: string): boolean {
  const v = p.trim();
  const digits = v.replace(/\D/g, "").length;
  return /^\+?[0-9 ]+$/.test(v) && digits >= 8 && digits <= 15 && v.length <= 20;
}

function line(e: BrandErrors, field: string, value: string, max: number, what: string) {
  if (CONTROL.test(value)) e[field] = "Remove the special characters.";
  else if (letters(value) > max) e[field] = `Keep the ${what} to ${max} characters or fewer.`;
}

function email(e: BrandErrors, field: string, value: string) {
  if (value.trim() && !EMAIL.test(value.trim())) e[field] = "Use an email address like care@example.com.";
}

function phone(e: BrandErrors, field: string, value: string) {
  if (value.trim() && !goodPhone(value)) e[field] = "Use a phone number of 8 to 15 digits, like +91 98765 43210.";
}

export function validateBrand(v: BrandValues): BrandErrors {
  const e: BrandErrors = {};
  line(e, "brand.name", v.name, BRAND_MAX.name, "name");
  if (!v.name.trim() && !e["brand.name"]) e["brand.name"] = "Give the store its name.";
  line(e, "brand.tagline", v.tagline, BRAND_MAX.tagline, "line");
  email(e, "contact.email", v.email);
  phone(e, "contact.phone", v.phone);
  line(e, "contact.hours", v.hours, BRAND_MAX.hours, "hours");
  v.questions.forEach((q, i) => {
    if (q.answer.trim() && !q.question.trim()) e[`contact.questions.${i}.question`] = "Write the question.";
    if (q.question.trim() && !q.answer.trim()) e[`contact.questions.${i}.answer`] = "Write the answer, or remove the question.";
  });
  line(e, "seo.title", v.seo.title, BRAND_MAX.seoTitle, "title");
  if (!v.seo.title.trim() && !e["seo.title"]) e["seo.title"] = "Give the store a title for search results.";
  line(e, "seo.title_template", v.seo.template, BRAND_MAX.seoTemplate, "pattern");
  const tmpl = v.seo.template.trim();
  if (!e["seo.title_template"] && tmpl.split(PAGE_PLACEHOLDER).length !== 2) e["seo.title_template"] = "Put %s once where the page's own title goes, like %s | NORAVÉ.";
  else if (!e["seo.title_template"] && tmpl.split("%").length !== 2) e["seo.title_template"] = "Use the % sign only in %s.";
  line(e, "seo.description", v.seo.description, BRAND_MAX.seoDescription, "description");
  Object.assign(e, validateMode(v.mode), validateApp(v.app), validateSeason(v.season), validateWomen(v.women));
  for (const k of FRAME_KEYS) line(e, `frame.${k}`, v.frame[k], frameMax(k), "words");
  // Each piece, a colon, then its names, as the server checks it (backend internal/site/frame.go searchNamesPart).
  const names = v.frame.search_names.replace(/^[;\s]+|[;\s]+$/g, "");
  if (names && names.split(";").some((part) => !/^[^:,;]+:[^:;]*[^:;,\s][^:;]*$/.test(part.trim()))) {
    e["frame.search_names"] ??= "Write the piece, a colon, then its other names, with ; before the next piece. Like hat: topi, cap; wallet: purse.";
  }
  // The blanks the store fills in on a piece's note (store issue #2), as the server checks them.
  for (const [k, blank, says] of FRAME_BLANKS) {
    const words = v.frame[k].trim();
    if (words && !words.includes(blank) && !e[`frame.${k}`]) e[`frame.${k}`] = `Keep ${blank} in the words, where the store puts ${says}.`;
  }
  return e;
}

/** The site settings parts of the draft save: brand, fonts, greys and highlight, search results, store mode, store design, the new store's words, the Home Screen app card, the season, the women's side and contact. */
export function toBrandBody(v: BrandValues, loaded?: Pick<BrandValues, "design" | "season" | "women">) {
  const t = trimmed(v);
  // The store design goes only when someone moved it, so an older open page never sends a stale switch.
  const design = !loaded || t.design !== loaded.design ? { design: t.design } : {};
  // The season too, for the same reason: an older page must never turn Christmas on or off by saving something else.
  const season = !loaded || JSON.stringify(t.season) !== JSON.stringify(trimSeason(loaded.season)) ? { season: t.season } : {};
  // And the women's side, so an older page never opens or closes it.
  const women = !loaded || !sameWomen(v.women, loaded.women) ? { women: t.women } : {};
  return {
    brand: { name: t.name, tagline: t.tagline },
    fonts: t.fonts,
    theme: t.theme,
    seo: { title: t.seo.title, title_template: t.seo.template, description: t.seo.description, ai_training_off: t.seo.aiTrainingOff, feed_off: t.seo.feedOff },
    mode: t.mode,
    ...design,
    ...season,
    ...women,
    frame: t.frame,
    app: t.app,
    contact: { email: t.email, phone: t.phone.replace(/\s+/g, " "), hours: t.hours, questions: t.questions },
  };
}
