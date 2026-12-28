import { ApiError, errorMessage } from "@/lib/api/client";
import { lineWords, markdownError, plainLine } from "@/lib/markdown";

import type { PagesBody, SectionBody } from "@/features/site/api/hooks";
import type { PageDoc, PagesDoc, Site } from "@/features/site/api/schemas";
import { CONTROL, goodLink } from "@/features/site/lib/home-form";

import { kindOf, LIMITS, RESERVED_SLUGS, sectionLabel, type PageKind, type SectionField, type SectionKind, type SectionType } from "./sections";

/** The id of the home page in the address bar: /pages/home. */
export const HOME_ID = "home";
/** The id of the women's front page: /pages/women. */
export const WOMEN_ID = "women";

/** Which kind of page an id is. The two front pages have no name, address or Journal part. */
export const pageKind = (id: string): PageKind => (id === HOME_ID || id === WOMEN_ID ? id : "page");

export type SectionValue = {
  id: string;
  type: string;
  hidden: boolean;
  eyebrow: string;
  headline: string;
  heading: string;
  body: string;
  ctaLabel: string;
  ctaHref: string;
  hat: boolean;
  productSlug: string;
  assetId: string;
  /** The public address of the photograph, filled in by the server. Empty for one just picked. */
  image: string;
  alt: string;
  x: number;
  y: number;
  caption: string;
  align: "left" | "center";
  /** How a products section shows its products. */
  layout: "grid" | "list";
  /** How many pieces a products section shows; 0 leaves it to the store, which shows 8. */
  count: number;
  /** The words of the link to the shop page under a products section; empty leaves it to the store. */
  viewAll: string;
  /** The words of the button of a featured or signup section; empty leaves it to the store. */
  buttonLabel: string;
  /** A signup also asks for offers with a box the shopper ticks (step 15g); its words, empty for the store's. */
  offers: boolean;
  offersLabel: string;
  /** The day a document was last changed, YYYY-MM-DD, or empty. */
  updated: string;
};

/** Whose Journal a story is in: men, women, or empty for both. */
export type StorySide = NonNullable<PageDoc["story"]>["side"];

/** The Journal part of a page (R5). It keeps its words while switched off. The cover is a photo section. */
export type StoryValue = { on: boolean; date: string; excerpt: string; cover: SectionValue; side: StorySide };
export type PageValue = { id: string; slug: string; title: string; hidden: boolean; seoTitle: string; seoDescription: string; sections: SectionValue[]; story: StoryValue };
export type PagesValues = { home: SectionValue[]; women: SectionValue[]; list: PageValue[] };
/** Refusals by field path inside one page: "title", "slug", "seo.title", "sections", "sections.2.headline", "sections.2.cta.href", "story.cover.alt". */
export type PageErrors = Record<string, string>;

export const EMPTY_PAGES: PagesValues = { home: [], women: [], list: [] };

const BASE32 = "abcdefghijklmnopqrstuvwxyz234567";

/** An id like s_k3x9a2bq. Made here once and never changed. */
export function newId(prefix: "p" | "s"): string {
  const bytes = new Uint8Array(8);
  if (typeof crypto !== "undefined" && crypto.getRandomValues) crypto.getRandomValues(bytes);
  else bytes.forEach((_, i) => (bytes[i] = Math.floor(Math.random() * 256)));
  return `${prefix}_${Array.from(bytes, (b) => BASE32[b % 32]).join("")}`;
}

export function blankSection(type: string): SectionValue {
  return { id: newId("s"), type, hidden: false, eyebrow: "", headline: "", heading: "", body: "", ctaLabel: "", ctaHref: "", hat: type === "hero", productSlug: "", assetId: "", image: "", alt: "", x: 50, y: 50, caption: "", align: "left", layout: "grid", count: 0, viewAll: "", buttonLabel: "", offers: false, offersLabel: "", updated: "" };
}

const blankStory = (): StoryValue => ({ on: false, date: "", excerpt: "", cover: { ...blankSection("photo"), id: "cover" }, side: "" });

export function blankPage(title: string, slug: string): PageValue {
  return { id: newId("p"), slug, title, hidden: false, seoTitle: "", seoDescription: "", sections: [], story: blankStory() };
}

function sectionFrom(s: PagesDoc["home"]["sections"][number]): SectionValue {
  return {
    ...blankSection(s.type),
    id: s.id,
    hidden: s.hidden,
    eyebrow: s.eyebrow ?? "",
    headline: s.headline ?? "",
    heading: s.heading ?? "",
    body: s.body ?? "",
    ctaLabel: s.cta?.label ?? "",
    ctaHref: s.cta?.href ?? "",
    hat: s.hat ?? false,
    productSlug: s.product_slug ?? "",
    assetId: s.asset_id ?? "",
    image: s.image ?? "",
    alt: s.alt ?? "",
    x: s.focus?.x ?? 50,
    y: s.focus?.y ?? 50,
    caption: s.caption ?? "",
    align: s.align === "center" ? "center" : "left",
    layout: s.layout === "list" ? "list" : "grid",
    count: s.count ?? 0,
    viewAll: s.view_all ?? "",
    buttonLabel: s.button_label ?? "",
    offers: s.offers ?? false,
    offersLabel: s.offers_label ?? "",
    updated: s.updated ?? "",
  };
}

/** The form's values from what the server sent. */
export function toPagesForm(site: Pick<Site, "pages">): PagesValues {
  const p = site.pages;
  return {
    home: p.home.sections.map(sectionFrom),
    women: p.women.sections.map(sectionFrom),
    list: p.list.map((pg) => ({ id: pg.id, slug: pg.slug, title: pg.title, hidden: pg.hidden, seoTitle: pg.seo.title, seoDescription: pg.seo.description, sections: pg.sections.map(sectionFrom), story: pg.story ? { on: pg.story.on, date: pg.story.date, excerpt: pg.story.excerpt, cover: sectionFrom(pg.story.cover), side: pg.story.side } : blankStory() })),
  };
}

/** What a type keeps when saved: its own fields only, trimmed, so a section that changed type shows no leftovers. */
function sectionBody(s: SectionValue): SectionBody {
  const has = (f: SectionField) => kindOf(s.type)?.fields.includes(f) ?? false;
  const out: SectionBody = { id: s.id, type: s.type, hidden: s.hidden };
  if (has("eyebrow")) out.eyebrow = s.eyebrow.trim();
  if (has("headline")) out.headline = s.headline.trim();
  if (has("heading")) out.heading = s.heading.trim();
  if (has("body")) out.body = s.body.trim();
  if (has("cta")) {
    const label = s.ctaLabel.trim();
    const href = s.ctaHref.trim();
    out.cta = label || href ? { label, href } : null;
  }
  if (has("hat")) out.hat = s.hat;
  if (has("product_slug")) out.product_slug = s.productSlug.trim();
  if (has("photo")) {
    out.asset_id = s.assetId;
    out.alt = s.alt.trim();
    out.focus = { x: s.x, y: s.y };
  }
  if (has("caption")) out.caption = s.caption.trim();
  if (has("align")) out.align = s.align;
  if (has("layout")) out.layout = s.layout;
  if (has("count") && s.count > 0) out.count = s.count;
  if (has("view_all") && s.viewAll.trim()) out.view_all = s.viewAll.trim();
  if (has("button_label") && s.buttonLabel.trim()) out.button_label = s.buttonLabel.trim();
  if (has("offers") && s.offers) {
    out.offers = true;
    if (s.offersLabel.trim()) out.offers_label = s.offersLabel.trim();
  }
  if (has("updated") && s.updated.trim()) out.updated = s.updated.trim();
  return out;
}

/** A page's Journal part, or nothing for a page that never was a story (the server leaves it out the same way). */
function storyBody({ on, date, excerpt, cover, side }: StoryValue): Pick<PagesBody["list"][number], "story"> {
  const words = excerpt.trim();
  return on || date || words || cover.assetId || cover.alt.trim() ? { story: { on, date, excerpt: words, cover: sectionBody(cover), ...(side ? { side } : {}) } } : {};
}

/** The pages part of the draft save: the whole document, as the server keeps it under one revision. */
export function toPagesBody(v: PagesValues): PagesBody {
  return {
    home: { sections: v.home.map(sectionBody) },
    women: { sections: v.women.map(sectionBody) },
    list: v.list.map((p) => ({ id: p.id, slug: p.slug.trim(), title: p.title.trim(), hidden: p.hidden, seo: { title: p.seoTitle.trim(), description: p.seoDescription.trim() }, sections: p.sections.map(sectionBody), ...storyBody(p.story) })),
  };
}

/** True when two documents say the same thing. Surrounding spaces and a picture's address do not count. */
export function samePages(a: PagesValues, b: PagesValues): boolean {
  return JSON.stringify(toPagesBody(a)) === JSON.stringify(toPagesBody(b));
}

/** The sections of the page being edited, which is a front page or one of the pages. */
export function sectionsOf(v: PagesValues, id: string): SectionValue[] | null {
  if (id === HOME_ID || id === WOMEN_ID) return v[id];
  return v.list.find((p) => p.id === id)?.sections ?? null;
}

export function withSections(v: PagesValues, id: string, sections: SectionValue[]): PagesValues {
  if (id === HOME_ID || id === WOMEN_ID) return { ...v, [id]: sections };
  return { ...v, list: v.list.map((p) => (p.id === id ? { ...p, sections } : p)) };
}

export function withPage(v: PagesValues, id: string, patch: Partial<PageValue>): PagesValues {
  return { ...v, list: v.list.map((p) => (p.id === id ? { ...p, ...patch } : p)) };
}

/** The sections in the order of `ids`. Anything not named stays at the end. */
export function byIds(sections: readonly SectionValue[], ids: readonly string[]): SectionValue[] {
  const picked = ids.flatMap((id) => sections.filter((s) => s.id === id));
  return [...picked, ...sections.filter((s) => !ids.includes(s.id))];
}

/** Whether a page has partner profiles (person sections), and whether they all show on the store. */
export function partnersState(sections: readonly SectionValue[]): "none" | "shown" | "hidden" | "mixed" {
  const people = sections.filter((s) => s.type === "person");
  if (people.length === 0) return "none";
  const hidden = people.filter((s) => s.hidden).length;
  if (hidden === 0) return "shown";
  return hidden === people.length ? "hidden" : "mixed";
}

/** Every partner profile shown or hidden at once. Other sections and the order stay as they are. */
export function setPartnersShown(sections: readonly SectionValue[], shown: boolean): SectionValue[] {
  return sections.map((s) => (s.type === "person" ? { ...s, hidden: !shown } : s));
}

/** The kinds of section a page can carry. */
export const kindsFor = (page: PageKind, kinds: readonly SectionKind[]) => kinds.filter((k) => k.only?.includes(page) ?? true);

/** Why a section of this type cannot be added now, or null when it can. */
export function cannotAdd(sections: readonly SectionValue[], type: SectionType): string | null {
  if (sections.length >= LIMITS.sections) return `A page can have up to ${LIMITS.sections} sections.`;
  if (kindOf(type)?.once && sections.some((s) => s.type === type)) return `A page can have only one ${sectionLabel(type).toLowerCase()} section.`;
  return null;
}

/** A web address from a title: lowercase words with single dashes. */
export function slugify(title: string): string {
  return title
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, LIMITS.slugMax)
    .replace(/-+$/, "");
}

const SLUG = /^[a-z0-9]+(-[a-z0-9]+)*$/;

/** What is wrong with a web address in words, or null. `others` are the addresses the other pages use. */
export function slugError(slug: string, others: readonly string[]): string | null {
  const s = slug.trim();
  if (s.length < LIMITS.slugMin || s.length > LIMITS.slugMax || !SLUG.test(s)) return `Use ${LIMITS.slugMin} to ${LIMITS.slugMax} lowercase letters or numbers, with single dashes between words.`;
  if (RESERVED_SLUGS.includes(s)) return "The store already uses this web address. Choose another.";
  if (others.includes(s)) return "Another page already has this web address.";
  return null;
}

const PLAIN_TEXT = "can only hold plain text.";

/** The same rules the server has for one section, keyed like the server: sections.<i>.<field>. */
export function validateSection(s: SectionValue, i: number): PageErrors {
  const e: PageErrors = {};
  const at = `sections.${i}`;
  const kind = kindOf(s.type);
  if (!kind) return e;
  const has = (f: SectionField) => kind.fields.includes(f);
  const md = (field: string, value: string, mk: "line" | "text" | "doc", label: string, max: number) => {
    const v = value.trim();
    const msg = CONTROL.test(v) ? `The ${label} ${PLAIN_TEXT}` : markdownError(v, mk, label, max);
    if (msg) e[`${at}.${field}`] = msg;
  };
  const person = s.type === "person";
  if (has("eyebrow")) md("eyebrow", s.eyebrow, "line", person ? "role" : "eyebrow", person ? LIMITS.personRole : LIMITS.eyebrow);
  if (has("headline")) md("headline", s.headline, "line", "headline", LIMITS.headline);
  if (has("heading")) md("heading", s.heading, "line", person ? "name" : "heading", person ? LIMITS.personName : s.type === "lookbook" ? LIMITS.lookbookHeading : LIMITS.sectionHeading);
  if (has("body")) md("body", s.body, s.type === "document" ? "doc" : "text", person ? "words" : "text", s.type === "hero" ? LIMITS.heroBody : s.type === "signup" ? LIMITS.signupWords : s.type === "document" ? LIMITS.docBody : person ? LIMITS.personWords : LIMITS.textBody);
  if (has("updated") && s.updated.trim() && !/^\d{4}-\d{2}-\d{2}$/.test(s.updated.trim())) e[`${at}.updated`] = "Use a day like 2026-11-16.";
  if (has("button_label")) {
    const label = s.buttonLabel.trim();
    if (label.length > LIMITS.ctaLabel) e[`${at}.button_label`] = `The button text can be up to ${LIMITS.ctaLabel} characters.`;
    else if (CONTROL.test(label)) e[`${at}.button_label`] = `The button text ${PLAIN_TEXT}`;
  }
  if (has("offers") && s.offers) {
    const words = s.offersLabel.trim();
    if ([...words].length > LIMITS.offersBox) e[`${at}.offers_label`] = `The words beside the box can be up to ${LIMITS.offersBox} characters.`;
    else if (CONTROL.test(words)) e[`${at}.offers_label`] = `The words beside the box ${PLAIN_TEXT}`;
  }
  if (has("caption")) md("caption", s.caption, "line", "caption", LIMITS.caption);
  if (has("cta")) {
    const label = s.ctaLabel.trim();
    const href = s.ctaHref.trim();
    if (label.length > LIMITS.ctaLabel) e[`${at}.cta.label`] = `The button text can be up to ${LIMITS.ctaLabel} characters.`;
    else if (CONTROL.test(label)) e[`${at}.cta.label`] = `The button text ${PLAIN_TEXT}`;
    if (label && !href) e[`${at}.cta`] = "Add the link the button goes to, or clear the button text.";
    else if (!label && href) e[`${at}.cta`] = "Add the text on the button, or clear the link.";
    else if (href && !goodLink(href)) e[`${at}.cta.href`] = "Use a path like /collections/hats or an address that starts with https://.";
  }
  if (has("photo")) {
    if ([...s.alt.trim()].length > LIMITS.alt) e[`${at}.alt`] = `Keep the description to ${LIMITS.alt} characters or fewer.`;
    else if (CONTROL.test(s.alt)) e[`${at}.alt`] = `The description ${PLAIN_TEXT}`;
    if (![s.x, s.y].every((n) => Number.isInteger(n) && n >= 0 && n <= 100)) e[`${at}.focus`] = "The focus point must be between 0 and 100.";
  }
  if (has("product_slug") && s.productSlug.trim() && (s.productSlug.trim().length > LIMITS.productSlug || !SLUG.test(s.productSlug.trim()))) e[`${at}.product_slug`] = "Choose a product from the list.";
  return e;
}

/** Everything wrong with one page (or a front page, which has no title or address) before saving. */
export function validatePage(v: PagesValues, id: string): PageErrors {
  const e: PageErrors = {};
  const sections = sectionsOf(v, id);
  if (!sections) return e;
  if (pageKind(id) === "page") {
    const p = v.list.find((x) => x.id === id);
    if (p) {
      const sErr = slugError(p.slug, v.list.filter((x) => x.id !== id).map((x) => x.slug.trim()));
      if (sErr) e.slug = sErr;
      if ([...p.title.trim()].length > LIMITS.pageTitle) e.title = `Keep the title to ${LIMITS.pageTitle} characters or fewer.`;
      else if (CONTROL.test(p.title)) e.title = `The title ${PLAIN_TEXT}`;
      if ([...p.seoTitle.trim()].length > LIMITS.seoTitle) e["seo.title"] = `Keep the search title to ${LIMITS.seoTitle} characters or fewer.`;
      if ([...p.seoDescription.trim()].length > LIMITS.seoDescription) e["seo.description"] = `Keep the search description to ${LIMITS.seoDescription} characters or fewer.`;
      if ([...p.story.excerpt.trim()].length > LIMITS.excerpt) e["story.excerpt"] = `Keep the excerpt to ${LIMITS.excerpt} characters or fewer.`;
      else if (CONTROL.test(p.story.excerpt)) e["story.excerpt"] = `The excerpt ${PLAIN_TEXT}`;
      if ([...p.story.cover.alt.trim()].length > LIMITS.alt) e["story.cover.alt"] = `Keep the description to ${LIMITS.alt} characters or fewer.`;
    }
  }
  if (sections.length > LIMITS.sections) e.sections = `Keep to ${LIMITS.sections} sections.`;
  const seen = new Set<string>();
  sections.forEach((s, i) => {
    Object.assign(e, validateSection(s, i));
    if (kindOf(s.type)?.once) {
      if (seen.has(s.type)) e[`sections.${i}.type`] = `A page can have only one ${sectionLabel(s.type).toLowerCase()} section.`;
      seen.add(s.type);
    }
  });
  return e;
}

/** The server path of a page's refusals, for the page being edited. */
function prefixOf(v: PagesValues, id: string): string | null {
  if (id === HOME_ID || id === WOMEN_ID) return `pages.${id}.`;
  const i = v.list.findIndex((p) => p.id === id);
  return i < 0 ? null : `pages.list.${i}.`;
}

/**
 * Puts an API refusal on the right field of the page being edited. Refusals about another page come back as
 * `other` and what has no field as `rest`, both to show above the buttons.
 */
export function mapPagesError(e: unknown, v: PagesValues, id: string): { errors: PageErrors; other: string[]; rest: string | null } {
  if (!(e instanceof ApiError)) return { errors: {}, other: [], rest: errorMessage(e) };
  const prefix = prefixOf(v, id);
  const errors: PageErrors = {};
  const other: string[] = [];
  for (const [name, message] of Object.entries(e.fields ?? {})) {
    if (!name.startsWith("pages")) continue;
    if (prefix && name.startsWith(prefix)) errors[name.slice(prefix.length)] = String(message);
    else other.push(String(message));
  }
  const found = Object.keys(errors).length + other.length > 0;
  return { errors, other, rest: found ? null : e.message };
}

/** One line saying what a section holds, for its card. */
export function sectionSummary(s: SectionValue): string {
  const line = (md: string) => plainLine(lineWords(md.split("\n")[0] ?? "")).trim();
  switch (s.type) {
    case "hero":
      return line(s.headline) || "No headline yet";
    case "text":
      return line(s.heading) || line(s.body) || "No text yet";
    case "photo":
      return s.assetId ? s.alt.trim() || "No description yet" : "No photograph yet";
    case "featured":
      return s.productSlug ? s.productSlug : "No product chosen yet";
    case "products":
      return line(s.heading) || (s.layout === "list" ? "Every product, as a list" : "Every product on the store");
    case "band":
      return "A line of product names";
    case "trending":
      return "The trending rail";
    case "lookbook":
      return line(s.heading) || "Every look you show";
    case "tiles":
      return line(s.heading) || "A tile for each category";
    case "signup":
      return line(s.heading) || "Notify me for every new batch";
    case "document":
      return line(s.heading) || "No title yet";
    case "door":
      return line(s.heading) || "The way to the women's side";
    case "journal":
      return line(s.heading) || "The newest women's stories";
    case "person":
      return [line(s.heading) || "No name yet", line(s.eyebrow)].filter(Boolean).join(", ");
    default:
      return "Not available";
  }
}

/**
 * Today's home text and photograph as sections. The order the store home shows them: the hero with the house
 * hat, the trending rail, the featured product, the products, then the photograph and the band of names.
 * `featuredSlug` is the product the store features (its first); left out, the featured section is too.
 */
export function legacyStarter(home: Site["home"], featuredSlug: string | null): SectionValue[] {
  const out: SectionValue[] = [{ ...blankSection("hero"), eyebrow: home.eyebrow ?? "", headline: home.headline ?? "", body: home.body ?? "", ctaLabel: home.cta?.label ?? "", ctaHref: home.cta?.href ?? "", hat: true }];
  out.push(blankSection("trending"));
  if (featuredSlug) out.push({ ...blankSection("featured"), productSlug: featuredSlug });
  out.push(blankSection("products"));
  if (home.hero) out.push({ ...blankSection("photo"), assetId: home.hero.asset_id, image: home.hero.url ?? "", alt: home.hero.alt ?? "", x: home.hero.focus.x, y: home.hero.focus.y });
  out.push(blankSection("band"));
  return out;
}

/** The women's front page as the store draws it while it has no sections (store: v2/women/first-sections.ts), to change from there. */
export function womenStarter(title: string): SectionValue[] {
  return [{ ...blankSection("hero"), headline: title, ctaLabel: "Shop women", ctaHref: "/women/shop", hat: true }, blankSection("trending"), blankSection("lookbook"), blankSection("products")];
}

/** The product the home page's main card shows: the first featured section that is switched on, or "" for none. */
export function mainCardOf(home: readonly SectionValue[]): string {
  return home.find((s) => s.type === "featured" && !s.hidden)?.productSlug ?? "";
}

export type MainCardPlan = { values: PagesValues; replaced: string; how: "same" | "swap" | "show" | "add"; refused: string | null };

/**
 * The pages document with `slug` as the home page's main card: the first featured section that shows takes it,
 * else the first switched off one is switched on with it, else a new one goes under the hero. A home page not
 * built yet starts from today's home, so nothing else on it changes. `replaced` is the product shown before.
 */
export function mainCardPlan(site: Pick<Site, "pages" | "home">, slug: string): MainCardPlan {
  const values = toPagesForm(site);
  if (values.home.length === 0) return { values: { ...values, home: legacyStarter(site.home, slug) }, replaced: "", how: "add", refused: null };
  const home = values.home;
  const shown = home.findIndex((s) => s.type === "featured" && !s.hidden);
  const off = home.findIndex((s) => s.type === "featured");
  const at = shown >= 0 ? shown : off;
  if (at >= 0) {
    const replaced = shown >= 0 ? home[at].productSlug : "";
    const how = shown < 0 ? "show" : replaced === slug ? "same" : "swap";
    return { values: { ...values, home: home.map((s, i) => (i === at ? { ...s, productSlug: slug, hidden: false } : s)) }, replaced, how, refused: null };
  }
  if (home.length >= LIMITS.sections) return { values, replaced: "", how: "add", refused: `The home page has the most sections it can take (${LIMITS.sections}). Take one away in Pages first.` };
  const hero = home.findIndex((s) => s.type === "hero");
  const next = [...home];
  next.splice(hero + 1, 0, { ...blankSection("featured"), productSlug: slug });
  return { values: { ...values, home: next }, replaced: "", how: "add", refused: null };
}

/**
 * The home page sections the new store plays as one story reel (19d3), by the store's own rule (store
 * src/v2/home/opening.ts openingOf) over the sections shoppers see: a hero without the hat and the Featured sections
 * straight after it, or a run of Featured sections at the top. Empty when the top is anything else.
 */
export function storyReelIds(sections: readonly SectionValue[]): Set<string> {
  const shown = sections.filter((s) => !s.hidden);
  const first = shown[0];
  const hero = first?.type === "hero" && !first.hat ? first : null;
  const ids: string[] = [];
  for (let i = hero ? 1 : 0; shown[i]?.type === "featured"; i++) ids.push(shown[i].id);
  if (ids.length === 0) return new Set();
  return new Set(hero ? [hero.id, ...ids] : ids);
}
