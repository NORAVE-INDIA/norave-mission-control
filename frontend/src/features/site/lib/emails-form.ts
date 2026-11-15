import { checkMarkdown, markdownError } from "@/lib/markdown";

import type { DraftBody } from "../api/hooks";
import type { EmailKind, Site } from "../api/schemas";

/**
 * The customer emails form (S6f): the subject and body of every email, by kind. The same rules as the server
 * (backend internal/site/emails.go, which has the last word), so mistakes show while typing. Errors are keyed by
 * the server's field names (emails.invoice.subject, emails.invoice.body). Details are written {name}; one counts
 * as one letter, and a {name} the email does not know is refused.
 */

export const EMAIL_MAX = { subject: 120, body: 2000 } as const;

export type EmailValues = Record<string, { subject: string; body: string }>;
export type EmailErrors = Record<string, string>;

/** What the owner sees until they write their own: the default words of the kind. */
export const defaultsOf = (k: EmailKind) => ({ subject: k.default_subject, body: k.default_body });

/** The form from what the server sent: each kind's words as a customer would get them. */
export function toEmailsForm(site: Site): EmailValues {
  const out: EmailValues = {};
  for (const k of site.email_kinds) {
    const t = site.emails[k.key];
    out[k.key] = { subject: t?.subject || k.default_subject, body: t?.body || k.default_body };
  }
  return out;
}

const trimmed = (v: EmailValues) => JSON.stringify(Object.entries(v).sort(([a], [b]) => a.localeCompare(b)).map(([k, t]) => [k, t.subject.trim(), t.body.trim()]));

/** True when two forms say the same thing. Surrounding spaces do not count. */
export function sameEmails(a: EmailValues, b: EmailValues): boolean {
  return trimmed(a) === trimmed(b);
}

/** True when this kind says exactly what the default says. */
export function isDefault(k: EmailKind, t: { subject: string; body: string }): boolean {
  return t.subject.trim() === k.default_subject && t.body.trim() === k.default_body;
}

/** What a save sends: every kind with its words. The server keeps only what differs from the default. */
export function toEmailsBody(v: EmailValues): NonNullable<DraftBody["emails"]> {
  const out: NonNullable<DraftBody["emails"]> = {};
  for (const [k, t] of Object.entries(v)) out[k] = { subject: t.subject.trim(), body: t.body.trim() };
  return out;
}

const DETAIL = /\{([a-z_]+)\}/g;
const PRIVATE = "";
const BAD_CHARS = /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f‎‏‪-‮⁦-⁩؜-]/;

/** The wording with every detail the email knows turned into one character, as the server counts it. */
export function protect(text: string, k: EmailKind): string {
  const known = new Set(k.placeholders.map((p) => p.name));
  return text.replace(DETAIL, (m, name: string) => (known.has(name) ? PRIVATE : m));
}

/** The letters a reader sees: a detail counts as one. */
export function emailLetters(text: string, k: EmailKind, kind: "subject" | "body"): number {
  const p = protect(text.trim(), k);
  return kind === "subject" ? [...p].length : checkMarkdown(p, "text").visible;
}

function unknownDetail(text: string, k: EmailKind): string | null {
  const known = k.placeholders.map((p) => p.name);
  for (const m of text.matchAll(DETAIL)) if (!known.includes(m[1])) return m[1];
  return null;
}

function unknownMessage(name: string, k: EmailKind): string {
  return `{${name}} is not available in this email. You can fill in: ${k.placeholders.map((p) => `${p.label} {${p.name}}`).join(", ")}.`;
}

function subjectError(k: EmailKind, raw: string): string | null {
  const s = raw.trim();
  if (/[\r\n]/.test(s) || BAD_CHARS.test(s)) return "Keep the subject on one line, without special characters.";
  const bad = unknownDetail(s, k);
  if (bad) return unknownMessage(bad, k);
  if ([...s].length > EMAIL_MAX.subject * 4) return `Keep the subject to ${EMAIL_MAX.subject} letters or fewer.`;
  const n = emailLetters(s, k, "subject");
  if (n === 0) return "Write a subject.";
  if (n > EMAIL_MAX.subject) return `Keep the subject to ${EMAIL_MAX.subject} letters or fewer. This is ${n}.`;
  return null;
}

function bodyError(k: EmailKind, raw: string): string | null {
  const s = raw.trim();
  if (BAD_CHARS.test(s.replace(/[\r\n\t]/g, ""))) return "Remove the special characters.";
  if ([...s].length > EMAIL_MAX.body * 4) return `Keep the email to ${EMAIL_MAX.body} letters or fewer.`;
  const bad = unknownDetail(s, k);
  if (bad) return unknownMessage(bad, k);
  const p = protect(s, k);
  if (/\]\([^)]*|<https?:[^>]*/.test(p)) return "A link address cannot hold a detail like {customer_name}. Use it in the words of the link instead.";
  if (p === "") return "Write the email.";
  return markdownError(p, "text", "email", EMAIL_MAX.body);
}

/** The same checks as the server. A kind with both fields empty is a reset on the server, so it is a mistake here. */
export function validateEmails(v: EmailValues, kinds: EmailKind[]): EmailErrors {
  const out: EmailErrors = {};
  for (const k of kinds) {
    const t = v[k.key];
    if (!t) continue;
    const sub = subjectError(k, t.subject);
    const body = bodyError(k, t.body);
    if (sub) out[`emails.${k.key}.subject`] = sub;
    if (body) out[`emails.${k.key}.body`] = body;
    if (!body) {
      const all = t.subject + t.body;
      const missing = k.placeholders.find((p) => p.required && !all.includes(`{${p.name}}`));
      if (missing) out[`emails.${k.key}.body`] = `This email needs {${missing.name}} (${missing.label.toLowerCase()}) in it.`;
    }
  }
  return out;
}
