import type { Site } from "../api/schemas";
import { goodLink } from "./home-form";

/**
 * The footer form (S6f): the note, social links and columns of links. The same limits and rules as the server
 * (backend internal/site/footer.go), so mistakes show while typing. Errors are keyed by the server's field
 * names, so a refusal from the server lands on the same field.
 */

export const FOOTER_LIMITS = { note: 300, columns: 5, links: 10, title: 30, label: 40, social: 8 } as const;

/** Where a social link may point. Each must go to that network's own site. */
export const NETWORKS = [
  { value: "instagram", label: "Instagram", hosts: ["instagram.com"] },
  { value: "amazon", label: "Amazon", hosts: ["amazon.in", "amazon.com"] },
  { value: "facebook", label: "Facebook", hosts: ["facebook.com"] },
  { value: "youtube", label: "YouTube", hosts: ["youtube.com", "youtu.be"] },
  { value: "whatsapp", label: "WhatsApp", hosts: ["wa.me", "whatsapp.com"] },
  { value: "pinterest", label: "Pinterest", hosts: ["pinterest.com", "pin.it"] },
  { value: "x", label: "X", hosts: ["x.com", "twitter.com"] },
] as const;

export type FooterLinkValue = { key: string; label: string; href: string; on: boolean };
export type FooterColumnValue = { key: string; title: string; links: FooterLinkValue[] };
export type FooterSocialValue = { key: string; network: string; href: string };
export type FooterValues = { note: string; social: FooterSocialValue[]; columns: FooterColumnValue[] };
export type FooterErrors = Record<string, string>;

let counter = 0;
/** A key that only lives in this tab, so rows keep their place while they are moved or removed. */
export const newKey = () => `f${++counter}`;

export function toFooterForm(site: Site): FooterValues {
  const f = site.footer;
  return {
    note: f.note,
    social: f.social.map((s) => ({ key: newKey(), network: s.network, href: s.href })),
    columns: f.columns.map((c) => ({ key: newKey(), title: c.title, links: c.links.map((l) => ({ key: newKey(), label: l.label, href: l.href, on: l.on })) })),
  };
}

const plain = (v: FooterValues) =>
  JSON.stringify([
    v.note.trim(),
    v.social.map((s) => [s.network, s.href.trim()]),
    v.columns.map((c) => [c.title.trim(), c.links.map((l) => [l.label.trim(), l.href.trim(), l.on])]),
  ]);

/** True when two footers say the same thing. Row keys and surrounding spaces do not count. */
export function sameFooter(a: FooterValues, b: FooterValues): boolean {
  return plain(a) === plain(b);
}

const CONTROL = /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/;

function onHost(href: string, hosts: readonly string[]): boolean {
  try {
    const u = new URL(href);
    const host = u.hostname.toLowerCase();
    return u.protocol === "https:" && hosts.some((h) => host === h || host.endsWith(`.${h}`));
  } catch {
    return false;
  }
}

export function validateFooter(v: FooterValues): FooterErrors {
  const e: FooterErrors = {};
  if (v.note.length > FOOTER_LIMITS.note) e["footer.note"] = `Keep the note to ${FOOTER_LIMITS.note} characters or fewer. This is ${v.note.length}.`;
  else if (CONTROL.test(v.note)) e["footer.note"] = "The note can only hold plain text.";
  const seen = new Set<string>();
  v.social.forEach((s, i) => {
    const n = NETWORKS.find((x) => x.value === s.network);
    const field = `footer.social.${i}`;
    if (!n) e[field] = "Choose where this link goes.";
    else if (seen.has(s.network)) e[field] = `${n.label} is in the list twice.`;
    else if (!onHost(s.href.trim(), n.hosts)) e[field] = `Paste the https address of the ${n.label} page, for example https://${n.hosts[0]}/norave.india.`;
    seen.add(s.network);
  });
  v.columns.forEach((c, ci) => {
    const cf = `footer.columns.${ci}`;
    if (!c.title.trim()) e[`${cf}.title`] = "Give the column a heading.";
    else if (c.title.length > FOOTER_LIMITS.title) e[`${cf}.title`] = `Keep the heading to ${FOOTER_LIMITS.title} characters or fewer.`;
    c.links.forEach((l, li) => {
      const lf = `${cf}.links.${li}`;
      if (!l.label.trim()) e[`${lf}.label`] = "Give the link its text.";
      else if (l.label.length > FOOTER_LIMITS.label) e[`${lf}.label`] = `Keep the link text to ${FOOTER_LIMITS.label} characters or fewer.`;
      if (!goodLink(l.href.trim())) e[`${lf}.href`] = "Use a page on this store like /products/classic-leather-belt, or an address starting with https://.";
    });
  });
  return e;
}

/** The footer part of the draft save. */
export function toFooterBody(v: FooterValues) {
  return {
    note: v.note.trim(),
    social: v.social.map((s) => ({ network: s.network, href: s.href.trim() })),
    columns: v.columns.map((c) => ({ title: c.title.trim(), links: c.links.map((l) => ({ label: l.label.trim(), href: l.href.trim(), on: l.on })) })),
  };
}
