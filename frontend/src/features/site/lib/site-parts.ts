import { lineWords, plainLine } from "@/lib/markdown";

import { sameAnnouncement, type AnnouncementValues } from "./announcement-form";
import type { BrandValues } from "./brand-form";
import { sameCheckout, type CheckoutValues } from "./checkout-form";
import { BODY_FONTS, HEADING_FONTS } from "./fonts";
import { sameFooter, type FooterValues } from "./footer-form";
import { GREY_SETS } from "./greys";
import { sameForm, type HomeValues } from "./home-form";
import { sameMenu, type MenuValues } from "./menu-form";
import { sameNotice, type NoticeValues } from "./notice-form";
import { sameNotify, type NotifyValues } from "./notify-form";
import { sameRedirects, type RedirectValues } from "./redirect-form";
import { seasonLine } from "./season-form";
import { sameWomen, womenLine } from "./women-form";

/**
 * The Site hub's parts (E5): each card on /site opens one of these, at /site?part=<id>, showing only its own cards
 * (the sections, by their old #ids, so /site#menu and the search bar still land on the right card).
 */
export const SITE_PARTS = [
  { id: "mode", title: "Store mode", text: "Open for shoppers, or one page while the store gets ready. Which store people see.", sections: ["mode", "design"], previews: [] },
  { id: "brand", title: "Brand and contact", text: "The name on every page, and how shoppers reach you.", sections: ["brand", "contact"], previews: ["top", "contact"] },
  { id: "words", title: "Words on the store", text: "The announcement bar, the visit notice, Notify me, checkout, the new store's words and the Home Screen app.", sections: ["announcement", "notice", "notify", "checkout", "frame", "app"], previews: ["top"] },
  { id: "menu", title: "Menu and footer", text: "The links across the top and at the foot of every page.", sections: ["menu", "footer"], previews: ["top", "footer"] },
  { id: "home", title: "Home page", text: "The words and photograph at the top of the store.", sections: ["home"], previews: ["home"] },
  { id: "women", title: "Women's side", text: "Who sees the women's store, its moving colours, its own menu and its words in search results.", sections: ["women", "women-menu", "women-search"], previews: [] },
  { id: "look", title: "Look", text: "The fonts and the shade of grey across the store.", sections: ["fonts", "greys"], previews: ["top", "home", "footer"] },
  { id: "season", title: "Season", text: "The Christmas and New Year look: its dates, what it did, its words on both sides and where the lights show.", sections: ["season", "season-result", "season-words", "season-words-women", "season-lights"], previews: [] },
  { id: "emails", title: "Emails", text: "The words of the emails customers get.", sections: ["emails"], previews: [] },
  { id: "seo", title: "Search results", text: "How the store shows in search engines and when a link is shared.", sections: ["seo"], previews: [] },
  { id: "redirects", title: "Redirects", text: "Old store addresses and where they now lead.", sections: ["redirects"], previews: [] },
] as const;

export type SitePartId = (typeof SITE_PARTS)[number]["id"];

/** The part a section of the page (its old #id) belongs to. */
export function partOf(section: string): SitePartId | null {
  return SITE_PARTS.find((p) => (p.sections as readonly string[]).includes(section))?.id ?? null;
}

/** The ?part= of the address, when it names a part. */
export function readPart(raw: string | null | undefined): SitePartId | null {
  return SITE_PARTS.find((p) => p.id === raw)?.id ?? null;
}

/** Where a section opens: its part, scrolled to the section. */
export function sectionHref(section: string): string {
  const part = partOf(section);
  return part ? `/site?part=${part}#${section}` : "/site";
}

// The readiness list names where each item is fixed by these words (internal/site); "pages" is fixed in Pages.
const READY_PART: Record<string, SitePartId> = { text: "home", photograph: "home", announcement: "words", design: "mode", mode: "mode", contact: "brand", footer: "menu", menu: "menu", redirects: "redirects", season: "season", women: "women" };

/** The part a readiness item is fixed in, or null when it is fixed somewhere else (the pages, in Pages). */
export function readinessPart(section: string): SitePartId | null {
  return READY_PART[section] ?? null;
}

export type SitePreview = "top" | "home" | "footer" | "contact";

/** The store previews a part shows beside its cards; none for a part the previews do not show. */
export function partPreviews(part: SitePartId): readonly SitePreview[] {
  return SITE_PARTS.find((p) => p.id === part)?.previews ?? [];
}

// Field names of the site form and of the server's refusals, by what they start with (the home's have no prefix).
const FIELD_PART: [string, SitePartId][] = [
  ["footer", "menu"], ["nav", "menu"], ["announcement", "words"], ["notice", "words"], ["notify", "words"], ["checkout", "words"], ["frame", "words"], ["app", "words"],
  ["redirects", "redirects"], ["emails", "emails"], ["brand", "brand"], ["contact", "brand"], ["fonts", "look"], ["theme", "look"], ["seo", "seo"], ["mode", "mode"], ["design", "mode"], ["season", "season"], ["women", "women"],
];

/** The part a refused field is in, so a problem can name where to look. */
export function fieldPart(key: string): SitePartId {
  return FIELD_PART.find(([p]) => key === p || key.startsWith(`${p}.`))?.[1] ?? "home";
}

/** The titles of the parts, in the hub's order, for a message ("Look, Emails"). */
export function partNames(parts: ReadonlySet<SitePartId>): string {
  return SITE_PARTS.filter((p) => parts.has(p.id)).map((p) => p.title).join(", ");
}

export type HubValues = { home: HomeValues; brand: BrandValues; announcement: AnnouncementValues; menu: MenuValues; footer: FooterValues; redirects: RedirectValues; emails: number };

const MODE: Record<BrandValues["mode"]["state"], string> = { open: "Open for shoppers", coming_soon: "Shoppers see the opening soon page", maintenance: "Shoppers see the back shortly page" };
const DESIGN: Record<BrandValues["design"], string> = { current: "", team: "the new store on team devices", everyone: "everyone sees the new store" };
const line = (md: string) => plainLine(lineWords(md.split("\n")[0] ?? "")).trim();
const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** One plain line of what a part holds now, from what is on the page (typed changes included). */
export function partSummary(part: SitePartId, v: HubValues): string {
  switch (part) {
    case "mode":
      return [MODE[v.brand.mode.state], DESIGN[v.brand.design]].filter(Boolean).join(", ");
    case "brand":
      return [v.brand.name.trim() || "No name yet", v.brand.email.trim()].filter(Boolean).join(", ");
    case "words":
      return v.announcement.on && v.announcement.text.trim() ? `Announcement: ${line(v.announcement.text)}` : "The announcement bar is off";
    case "menu": {
      const footer = v.footer.columns.reduce((n, c) => n + c.links.filter((l) => l.on).length, 0);
      return `${count(v.menu.filter((l) => l.on).length, "menu link", "menu links")}, ${count(footer, "footer link", "footer links")}`;
    }
    case "home":
      return line(v.home.headline) || "No headline yet";
    case "look": {
      const heading = HEADING_FONTS.find((f) => f.key === v.brand.fonts.heading)?.name ?? "House style";
      const body = BODY_FONTS.find((f) => f.key === v.brand.fonts.body)?.name ?? "the body font";
      const greys = GREY_SETS.find((g) => g.key === v.brand.theme.greys)?.name ?? "Neutral";
      return `${heading} and ${body}, ${greys.toLowerCase()} greys`;
    }
    case "season":
      return seasonLine(v.brand.season, new Date());
    case "women":
      return womenLine(v.brand.women);
    case "emails":
      return count(v.emails, "email", "emails");
    case "seo":
      return v.brand.seo.title.trim() || "The store's own title";
    case "redirects":
      return v.redirects.length === 0 ? "No redirects" : count(v.redirects.length, "old address leads somewhere new", "old addresses lead somewhere new");
  }
}

/** Everything the site form holds, as the editor keeps it and as it was last loaded or saved. */
export type SiteForms = { form: HomeValues; footer: FooterValues; announcement: AnnouncementValues; notice: NoticeValues; notify: NotifyValues; checkout: CheckoutValues; menu: MenuValues; redirects: RedirectValues; brand: BrandValues };

const differs = (a: unknown, b: unknown) => JSON.stringify(a) !== JSON.stringify(b);

/** The parts with changes not saved yet, so their hub cards say so while the person is elsewhere. */
export function changedParts(now: SiteForms, was: SiteForms, emailsChanged: boolean): Set<SitePartId> {
  const out = new Set<SitePartId>();
  const b = now.brand;
  const o = was.brand;
  if (differs(b.mode, o.mode) || b.design !== o.design) out.add("mode");
  if (differs([b.name, b.tagline, b.email, b.phone, b.hours, b.questions], [o.name, o.tagline, o.email, o.phone, o.hours, o.questions])) out.add("brand");
  if (!sameAnnouncement(now.announcement, was.announcement) || !sameNotice(now.notice, was.notice) || !sameNotify(now.notify, was.notify) || !sameCheckout(now.checkout, was.checkout) || differs([b.frame, b.app], [o.frame, o.app])) out.add("words");
  if (!sameMenu(now.menu, was.menu) || !sameFooter(now.footer, was.footer)) out.add("menu");
  if (!sameForm(now.form, was.form)) out.add("home");
  if (differs([b.fonts, b.theme], [o.fonts, o.theme])) out.add("look");
  if (differs(b.season, o.season)) out.add("season");
  if (!sameWomen(b.women, o.women)) out.add("women");
  if (emailsChanged) out.add("emails");
  if (differs(b.seo, o.seo)) out.add("seo");
  if (!sameRedirects(now.redirects, was.redirects)) out.add("redirects");
  return out;
}
