import { markdownError } from "@/lib/markdown";

import type { Site } from "../api/schemas";
import { goodLink } from "./home-form";

/**
 * The announcement bar form (S6f): one Markdown line, an optional link and whether the bar shows. The same rules
 * as the server (backend internal/site/announcement.go), so mistakes show while typing. Errors are keyed by the
 * server's field names, so a refusal from the server lands on the same field.
 */

export const ANNOUNCEMENT_MAX = 100;

export type AnnouncementValues = { text: string; href: string; on: boolean };
export type AnnouncementErrors = Record<string, string>;

export function toAnnouncementForm(site: Site): AnnouncementValues {
  const a = site.announcement;
  return { text: a.text, href: a.href, on: a.on };
}

/** True when two bars say the same thing. Surrounding spaces do not count; the switch does. */
export function sameAnnouncement(a: AnnouncementValues, b: AnnouncementValues): boolean {
  return a.text.trim() === b.text.trim() && a.href.trim() === b.href.trim() && a.on === b.on;
}

const CONTROL = /[\u0000-\u001f\u007f]/;

export function validateAnnouncement(v: AnnouncementValues): AnnouncementErrors {
  const e: AnnouncementErrors = {};
  const text = v.text.trim();
  const href = v.href.trim();
  if (CONTROL.test(v.text)) e["announcement.text"] = "Remove the special characters.";
  else if (!text && (v.on || href)) e["announcement.text"] = "Write the line for the bar, or switch the bar off.";
  else {
    const msg = markdownError(text, "line", "announcement", ANNOUNCEMENT_MAX);
    if (msg) e["announcement.text"] = msg;
  }
  if (href && !goodLink(href)) e["announcement.href"] = "Use a page on this store like /products/classic-leather-belt, or an address starting with https://.";
  return e;
}

/** The announcement part of the draft save. */
export function toAnnouncementBody(v: AnnouncementValues) {
  return { text: v.text.trim(), href: v.href.trim(), on: v.on };
}
