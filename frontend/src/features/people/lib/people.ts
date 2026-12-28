import { addDays, todayIst } from "@/features/visits/lib/visits";
import { formatDateIst } from "@/lib/format";

import type { Account, AccountBrief, Join, ListRow } from "../api/schemas";

/** Plain words and address parts for people and lists. */

export const DAY_CHOICES = [
  { value: "", label: "Any day" },
  { value: "today", label: "Today" },
  { value: "7", label: "Last 7 days" },
  { value: "30", label: "Last 30 days" },
] as const;

/** Who is in the list: everyone, only people with an account, or only people who joined Notify me (S8b-4). */
export const ACCOUNT_CHOICES = [
  { value: "", label: "Everyone" },
  { value: "yes", label: "With an account" },
  { value: "no", label: "Notify me only" },
] as const;

/** The days chosen in the address as a range, or null for any day. */
export function daysRange(choice: string | null, now: Date = new Date()): { from: string; to: string } | null {
  const today = todayIst(now);
  if (choice === "today") return { from: today, to: today };
  if (choice === "7") return { from: addDays(today, -6), to: today };
  if (choice === "30") return { from: addDays(today, -29), to: today };
  return null;
}

/** The value of a list in the address and the menu: product:<id> or collection:<id>. */
export function listValue(l: Pick<ListRow | Join, "kind" | "id">): string {
  return `${l.kind}:${l.id}`;
}

/** The query string for the people list. */
export function peopleQuery(f: { q: string; list: string; account?: string; days: string; page: number; size: number }, now: Date = new Date()): string {
  const q = new URLSearchParams({ page: String(f.page), size: String(f.size) });
  if (f.q.trim()) q.set("q", f.q.trim());
  if (f.list) q.set("list", f.list);
  if (f.account === "yes" || f.account === "no") q.set("account", f.account);
  const r = daysRange(f.days, now);
  if (r) {
    q.set("from", r.from);
    q.set("to", r.to);
  }
  return q.toString();
}

/** Who a person is on screen: their number, else their email. */
export function whoText(p: { phone: string; email: string }): string {
  return p.phone || p.email || "No details";
}

/** The account in a few words for the list: "Blocked", "Google" or "Email", with the day they signed up. */
export function accountText(a: AccountBrief | null): { label: string; day: string } | null {
  if (!a) return null;
  return { label: a.blocked ? "Blocked" : a.google ? "Google" : "Email", day: formatDateIst(new Date(a.signed_up_at)) };
}

/** How a shopper got in, for "Last signed in 18 Nov 2026 with Google". */
export function methodText(m: Account["last_method"]): string {
  if (m === "google") return "with Google";
  if (m === "email_code") return "with an email code";
  if (m === "password") return "with a password";
  return "";
}

/** The ways a shopper can sign in, in a sentence. An email code always works for an account. */
export function waysInText(a: Pick<Account, "google" | "password_set_at">): string {
  const ways = [a.google ? "Google" : null, "an email code", a.password_set_at ? "a password" : null].filter((w): w is string => w !== null);
  const text = ways.length === 1 ? ways[0] : `${ways.slice(0, -1).join(", ")} or ${ways[ways.length - 1]}`;
  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** "2 pieces" or "1 piece". */
export function piecesText(n: number): string {
  return n === 1 ? "1 piece" : `${n} pieces`;
}

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const AGES: Record<string, string> = { "18-24": "18 to 24", "25-34": "25 to 34", "35-44": "35 to 44", "45-54": "45 to 54", "55+": "55 and over" };
const GENDERS: Record<string, string> = { woman: "Woman", man: "Man", another: "Another", rather_not_say: "Rather not say" };
const PICTURE_NAMES = new Set(["hat", "buckle", "spur", "saddle", "horizon", "lasso", "boot", "leather", "feather", "concho", "cactus", "diamond"]);

/** What a person told the store's welcome, as words; "Not given" for each part they left out. */
export function aboutText(a: Account["about"]): { birthday: string; age: string; gender: string } {
  const month = MONTHS[a.birth_month - 1];
  return {
    birthday: a.birth_day > 0 && month ? `${a.birth_day} ${month}` : "Not given",
    age: AGES[a.age_range] ?? "Not given",
    gender: GENDERS[a.gender] ?? "Not given",
  };
}

/**
 * Which picture a person's account shows on the store: a NORAVÉ picture (Mission Control's own copy), their own photo
 * (read through the people route), their Google photo, or their initial (null).
 */
export function pictureOf(a: Pick<Account, "about" | "photo_url">, ownPhoto: string): string | null {
  const p = a.about.picture;
  if (p.startsWith("set:") && PICTURE_NAMES.has(p.slice(4))) return `/avatars/${p.slice(4)}.webp`;
  if (p === "upload") return ownPhoto;
  if (p === "" && a.photo_url) return a.photo_url;
  return null;
}

/** The line beside the account buttons for someone who may look but not act. */
export const ACCOUNT_ACTIONS_REFUSED = "Only owners and admins sign a shopper out or block them.";

/** The kind of list in a word. */
export function kindLabel(kind: "product" | "collection" | "variant" | "batch"): string {
  if (kind === "batch") return "Everyone who asked to hear of every batch";
  if (kind === "variant") return "Sold out size";
  return kind === "collection" ? "Collection" : "Product";
}

/** "Told 12 Nov 2026" or "Not told yet". */
export function toldText(told: string | null): string {
  return told ? `Told ${formatDateIst(new Date(told))}` : "Not told yet";
}

/** How many on a list are not told yet, in a sentence. */
export function untoldText(n: number): string {
  if (n <= 0) return "Everyone is told";
  return n === 1 ? "1 person not told yet" : `${n} people not told yet`;
}

/** Who still waits for a call or message about a piece that can be bought now, in a sentence. */
export function phoneText(n: number): string {
  return n === 1 ? "1 person left only a number" : `${n} people left only a number`;
}

/** The joins-per-day bar widths against the busiest day, 0 to 100. */
export function barWidths(days: readonly { joins: number }[]): number[] {
  const top = Math.max(0, ...days.map((d) => d.joins));
  return days.map((d) => (top > 0 ? Math.round((d.joins / top) * 100) : 0));
}

/** The confirmation after marking a list as told. */
export function markedText(n: number): string {
  if (n <= 0) return "Nobody was left to mark as told.";
  return n === 1 ? "1 person marked as told." : `${n} people marked as told.`;
}

/** The confirmation after removing a person. */
export const REMOVED_TEXT = "Removed from the list of people.";

/** Where someone signed up for every new batch: "Every new batch, from the home page", or "" for no signup. */
export function signupText(page: string): string {
  if (!page) return "";
  return page === "home" ? "Every new batch, from the home page" : `Every new batch, from /pages/${page}`;
}
