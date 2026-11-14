import type { Site } from "../api/schemas";
import { markdownError } from "@/lib/markdown";

import type { DraftBody } from "../api/hooks";

/** The most each field may hold. The one table the form, the counters and the checks all read. */
export const LIMITS = { eyebrow: 40, headline: 120, body: 600, ctaLabel: 30 } as const;

export type HeroValue = { assetId: string; x: number; y: number; url: string; alt: string };

export type HomeValues = {
  eyebrow: string;
  headline: string;
  body: string;
  ctaLabel: string;
  ctaHref: string;
  hero: HeroValue | null;
};

export type FieldName = "eyebrow" | "headline" | "body" | "ctaLabel" | "ctaHref" | "hero";
export const FIELD_NAMES: readonly FieldName[] = ["eyebrow", "headline", "body", "ctaLabel", "ctaHref", "hero"];
export type Errors = Partial<Record<FieldName, string>>;

export const EMPTY: HomeValues = { eyebrow: "", headline: "", body: "", ctaLabel: "", ctaHref: "", hero: null };

/** The form's values from what the server sent. */
export function toForm(site: Site): HomeValues {
  const h = site.home;
  return {
    eyebrow: h.eyebrow ?? "",
    headline: h.headline ?? "",
    body: h.body ?? "",
    ctaLabel: h.cta?.label ?? "",
    ctaHref: h.cta?.href ?? "",
    hero: h.hero ? { assetId: h.hero.asset_id, x: h.hero.focus.x, y: h.hero.focus.y, url: h.hero.url ?? "", alt: h.hero.alt ?? "" } : null,
  };
}

/** True when two forms say the same thing. Surrounding spaces do not count. */
export function sameForm(a: HomeValues, b: HomeValues): boolean {
  const t = (v: HomeValues) => JSON.stringify([v.eyebrow.trim(), v.headline.trim(), v.body.trim(), v.ctaLabel.trim(), v.ctaHref.trim(), v.hero && [v.hero.assetId, v.hero.x, v.hero.y]]);
  return t(a) === t(b);
}

export const CONTROL = /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/;

/** A path starting with one slash, or an https address. Anything else (javascript:, data:, //host) is refused. */
export function goodLink(href: string): boolean {
  if (href.startsWith("/")) return !href.startsWith("//") && !href.includes("\\") && !CONTROL.test(href);
  try {
    const u = new URL(href);
    return u.protocol === "https:" && u.hostname !== "";
  } catch {
    return false;
  }
}

/** The same rules the server has, so mistakes show while typing. The server still has the last word. */
export function validate(v: HomeValues): Errors {
  const e: Errors = {};
  // Markdown: the limit counts the letters a shopper reads, with the server's own words.
  const text = (name: "eyebrow" | "headline" | "body", label: string) => {
    const s = v[name].trim();
    const msg = CONTROL.test(s) ? `The ${label} can only hold plain text.` : markdownError(s, name === "body" ? "text" : "line", label, LIMITS[name]);
    if (msg) e[name] = msg;
  };
  text("eyebrow", "eyebrow");
  text("headline", "headline");
  text("body", "body");
  const label = v.ctaLabel.trim();
  const href = v.ctaHref.trim();
  if (v.ctaLabel.length > LIMITS.ctaLabel) e.ctaLabel = `The button text can be up to ${LIMITS.ctaLabel} characters.`;
  else if (CONTROL.test(v.ctaLabel)) e.ctaLabel = "The button text can only hold plain text.";
  if (label && !href) e.ctaHref = "Add the link the button goes to, or clear the button text.";
  else if (!label && href) e.ctaLabel = "Add the text on the button, or clear the link.";
  else if (href && !goodLink(href)) e.ctaHref = "Use a path like /collections/hats or an address that starts with https://.";
  if (v.hero && (!Number.isInteger(v.hero.x) || !Number.isInteger(v.hero.y) || v.hero.x < 0 || v.hero.x > 100 || v.hero.y < 0 || v.hero.y > 100)) e.hero = "The focus point must be between 0 and 100.";
  return e;
}

/** The body of the draft save. */
export function toDraftBody(v: HomeValues, revision: number | null): DraftBody {
  const label = v.ctaLabel.trim();
  const href = v.ctaHref.trim();
  return {
    revision,
    home: {
      eyebrow: v.eyebrow.trim(),
      headline: v.headline.trim(),
      body: v.body.trim(),
      cta: label && href ? { label, href } : null,
      hero: v.hero ? { asset_id: v.hero.assetId, focus: { x: v.hero.x, y: v.hero.y } } : null,
    },
  };
}
