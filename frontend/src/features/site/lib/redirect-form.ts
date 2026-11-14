import type { Site } from "../api/schemas";
import { newKey } from "./footer-form";
import { goodLink } from "./home-form";

/**
 * The redirects form (S6f): old store addresses and where they now lead. The same rules as the server (backend
 * internal/site/redirects.go), so mistakes show while typing. Errors are keyed by the server's field names
 * (redirects, redirects.0.from, redirects.0.to).
 */

export const REDIRECT_MAX = 100;

export type RedirectValue = { key: string; from: string; to: string };
export type RedirectValues = RedirectValue[];
export type RedirectErrors = Record<string, string>;

export function toRedirectForm(site: Site): RedirectValues {
  return site.redirects.map((r) => ({ key: newKey(), from: r.from, to: r.to }));
}

const plain = (v: RedirectValues) => JSON.stringify(v.map((r) => [r.from.trim(), r.to.trim()]));

/** True when two lists say the same thing. Row keys and surrounding spaces do not count. */
export function sameRedirects(a: RedirectValues, b: RedirectValues): boolean {
  return plain(a) === plain(b);
}

const MAX_LINK = 300;
const bytes = (v: string) => new TextEncoder().encode(v).length;

/** The old address as the store matches it (lower case, single slashes, no trailing slash), or null when it cannot be redirected. Mirrors the server. */
export function redirectPath(raw: string): string | null {
  let v = raw.trim();
  if (!v.startsWith("/") || v.startsWith("//") || /[ \t\r\n\\?#]/.test(v) || bytes(v) > MAX_LINK) return null;
  v = v.toLowerCase().replace(/\/{2,}/g, "/");
  if (v.length > 1) v = v.replace(/\/+$/, "");
  return v && v !== "/" ? v : null;
}

/** The store path a redirect leads to, without its query or fragment. */
const targetPath = (to: string) => redirectPath(to.split(/[?#]/)[0]);

/** A row left empty is not a redirect: it is left out instead of blocking the save. */
const blank = (r: RedirectValue) => !r.from.trim() && !r.to.trim();

export function validateRedirects(v: RedirectValues): RedirectErrors {
  const e: RedirectErrors = {};
  if (v.length > REDIRECT_MAX) e.redirects = `Keep to ${REDIRECT_MAX} redirects.`;
  const froms = new Map<string, number>();
  v.forEach((r, i) => {
    if (blank(r)) return;
    const from = redirectPath(r.from);
    if (!from) e[`redirects.${i}.from`] = "Use an old address on this store like /products/old-belt. The home page cannot be redirected.";
    else if (froms.has(from)) e[`redirects.${i}.from`] = "This old address is in the list twice.";
    else froms.set(from, i);
    if (!goodLink(r.to.trim()) || bytes(r.to.trim()) > MAX_LINK) e[`redirects.${i}.to`] = "Use a page on this store like /products/classic-leather-belt or an https address.";
  });
  v.forEach((r, i) => {
    const f = `redirects.${i}.to`;
    const to = r.to.trim();
    if (blank(r) || e[f] || !to.startsWith("/")) return;
    const target = targetPath(to);
    const from = redirectPath(r.from);
    if (target && from && target === from) e[f] = "An address cannot lead to itself.";
    else if (target && froms.has(target)) e[f] = `${target} is itself redirected. Send this one straight to where that one leads.`;
  });
  return e;
}

/** The redirects part of the draft save. */
export function toRedirectBody(v: RedirectValues) {
  return v.filter((r) => !blank(r)).map((r) => ({ from: r.from.trim(), to: r.to.trim() }));
}

export const newRedirect = (): RedirectValue => ({ key: newKey(), from: "", to: "" });
