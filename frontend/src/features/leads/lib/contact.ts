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
export function whatsappHref(phone: string): string | null {
  let d = phone.replace(/\D/g, "");
  if (d.length === 11 && d.startsWith("0")) d = d.slice(1);
  if (d.length === 10) d = `91${d}`;
  return d.length >= 11 && d.length <= 15 ? `https://wa.me/${d}` : null;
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
