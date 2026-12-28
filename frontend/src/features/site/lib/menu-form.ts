import type { Site } from "../api/schemas";
import { newKey, type FooterLinkValue } from "./footer-form";
import { goodLink } from "./home-form";

/**
 * The menu form (S6f): the links across the top of every store page, in order. The same rules as the server
 * (backend internal/site/nav.go), so mistakes show while typing. Errors are keyed by the server's field names
 * (nav, nav.0.label, nav.0.href), so a refusal from the server lands on the same field.
 */

export const MENU_LIMITS = { links: 6, label: 24 } as const;

export type MenuValues = FooterLinkValue[];
export type MenuErrors = Record<string, string>;

export function toMenuForm(site: Pick<Site, "nav">): MenuValues {
  return site.nav.map((l) => ({ key: newKey(), label: l.label, href: l.href, on: l.on }));
}

const plain = (v: MenuValues) => JSON.stringify(v.map((l) => [l.label.trim(), l.href.trim(), l.on]));

/** True when two menus say the same thing. Row keys and surrounding spaces do not count. */
export function sameMenu(a: MenuValues, b: MenuValues): boolean {
  return plain(a) === plain(b);
}

const CONTROL = /[\u0000-\u001f\u007f]/;

export function validateMenu(v: MenuValues): MenuErrors {
  const e: MenuErrors = {};
  if (v.length > MENU_LIMITS.links) e.nav = `Keep the menu to ${MENU_LIMITS.links} links.`;
  v.forEach((l, i) => {
    const f = `nav.${i}`;
    const label = l.label.trim();
    if (CONTROL.test(l.label)) e[`${f}.label`] = "Remove the special characters.";
    else if (!label) e[`${f}.label`] = "Give the link its text.";
    else if ([...label].length > MENU_LIMITS.label) e[`${f}.label`] = `Keep the link text to ${MENU_LIMITS.label} characters or fewer.`;
    if (!goodLink(l.href.trim())) e[`${f}.href`] = "Use a page on this store like /products/classic-leather-belt, or an address starting with https://.";
  });
  return e;
}

/** The menu part of the draft save. */
export function toMenuBody(v: MenuValues) {
  return v.map((l) => ({ label: l.label.trim(), href: l.href.trim(), on: l.on }));
}
