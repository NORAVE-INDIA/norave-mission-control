import type { Women } from "../api/schemas";
import { toMenuBody, toMenuForm, validateMenu, type MenuValues } from "./menu-form";

/**
 * The women's side (WOMENS-STORE-PLAN.md H2): who sees it, whether its colours move, its own menu and its words in
 * search results. The same rules as the server (backend internal/site/women.go), keyed by its field names
 * (women.state, women.nav.0.label, women.title), so a refusal lands on the same field.
 */

export const WOMEN_MAX = { title: 60, description: 160 } as const;

export type WomenValues = Omit<Women, "nav"> & { nav: MenuValues };

export const toWomenForm = (w: Women): WomenValues => ({ ...w, nav: toMenuForm(w) });

/** As it is saved: trimmed, without the rows' keys. */
export const toWomenBody = (v: WomenValues): Women => ({ state: v.state, wall: v.wall, nav: toMenuBody(v.nav), title: v.title.trim(), description: v.description.trim() });

export const sameWomen = (a: WomenValues, b: WomenValues): boolean => JSON.stringify(toWomenBody(a)) === JSON.stringify(toWomenBody(b));

export function validateWomen(v: WomenValues): Record<string, string> {
  const e = Object.fromEntries(Object.entries(validateMenu(v.nav)).map(([k, m]) => [`women.${k}`, m]));
  for (const k of ["title", "description"] as const) {
    if (/[\u0000-\u001f\u007f]/.test(v[k])) e[`women.${k}`] = "Remove the special characters.";
    else if ([...v[k].trim()].length > WOMEN_MAX[k]) e[`women.${k}`] = `Keep the ${k} to ${WOMEN_MAX[k]} characters or fewer.`;
  }
  return e;
}

/** The refusals of her menu, by the names the menu's own fields use (nav.0.label). */
export const womenMenuErrors = (errors: Record<string, string>) => Object.fromEntries(Object.entries(errors).flatMap(([k, m]) => (k.startsWith("women.nav") ? [[k.slice("women.".length), m]] : [])));

/** One line for the hub: who sees her side now. */
export const womenLine = (v: WomenValues): string => ({ off: "Off, nobody sees it", team: "On team devices only", everyone: "Open to everyone" })[v.state];

/** Her menu as Restore default shows it, one link a line. A link that is off says so, so a switched off one counts as changed. */
export const menuWords = (nav: { label: string; href: string; on: boolean }[]) => nav.map((l) => `${l.label.trim()}, ${l.href.trim()}${l.on ? "" : " (hidden)"}`).join("\n");
