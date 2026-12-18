import { formatDate } from "@/lib/format";

import { LEAD_KINDS, LEAD_STATUSES } from "../api/schemas";

/** A phone link that dials from a phone. */
export function telHref(phone: string): string | null {
  const digits = phone.replace(/[^\d+]/g, "");
  return digits.replace(/\D/g, "").length >= 6 ? `tel:${digits}` : null;
}

/**
 * A WhatsApp chat link. WhatsApp wants the number with its country code and no plus sign: a 10 digit
 * mobile number or one written with a leading 0 gets the home country code in front.
 */
export function whatsappHref(phone: string, text = ""): string | null {
  let d = phone.replace(/\D/g, "");
  if (d.length === 11 && d.startsWith("0")) d = d.slice(1);
  if (d.length === 10) d = `91${d}`;
  if (d.length < 11 || d.length > 15) return null;
  // WhatsApp opens the chat with these words typed in, ready to send.
  return `https://wa.me/${d}${text.trim() ? `?text=${encodeURIComponent(text.trim())}` : ""}`;
}

/** What Write it for me knows of a lead for a first message (E8e): who they are and the team's notes, nothing else. */
export function leadFacts(lead: { name: string; kind: string; category: string; notes: string }): string {
  return [`Business: ${lead.name}`, `Kind: ${kindLabel(lead.kind)}`, lead.category ? `Category: ${lead.category}` : "", lead.notes.trim() ? `Notes: ${lead.notes.trim().slice(0, 1000)}` : ""].filter(Boolean).join("\n");
}

/** A web address with its scheme, or null when it is not a usable link. */
export function webHref(url: string): string | null {
  const u = url.trim();
  if (!u) return null;
  return /^https?:\/\//i.test(u) ? u : `https://${u}`;
}

export function statusLabel(status: string): string {
  return LEAD_STATUSES.find((s) => s.value === status)?.label ?? status;
}

export function kindLabel(kind: string): string {
  return LEAD_KINDS.find((k) => k.value === kind)?.label ?? kind;
}

/** A follow up date like "14 Nov 2026", read as a calendar day (no time zone shift), or "Not set". */
export function followUpText(day: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
  if (!m) return "Not set";
  return formatDate(new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])));
}

/** "4.3 (57)" or "" */
export function ratingText(rating: number | null | undefined, reviews: number | null | undefined): string {
  if (rating == null) return "";
  return reviews ? `${rating.toFixed(1)} (${reviews.toLocaleString("en-IN")})` : rating.toFixed(1);
}
