import { markdownError } from "@/lib/markdown";

import type { Site } from "../api/schemas";

/**
 * The visit counting notice form (S7c): the sentence the store shows, and the words on its two buttons.
 * Empty means the store's own words. The same limits as the server, so mistakes show while typing; errors are
 * keyed by the server's field names.
 */

export const NOTICE_TEXT_MAX = 300;
export const NOTICE_LABEL_MAX = 30;

export const NOTICE_DEFAULTS = {
  text: "We count visits to make this store better. Allow us to remember this device, or count today only.",
  allow: "Allow",
  day: "Only today",
} as const;

export type NoticeValues = { text: string; allow: string; day: string };
export type NoticeErrors = Record<string, string>;

export function toNoticeForm(site: Site): NoticeValues {
  const n = site.notice;
  return { text: n.text, allow: n.allow, day: n.day };
}

export function sameNotice(a: NoticeValues, b: NoticeValues): boolean {
  return a.text.trim() === b.text.trim() && a.allow.trim() === b.allow.trim() && a.day.trim() === b.day.trim();
}

const CONTROL = /[\u0000-\u001f\u007f]/;

export function validateNotice(v: NoticeValues): NoticeErrors {
  const e: NoticeErrors = {};
  const text = v.text.trim();
  if (CONTROL.test(v.text)) e["notice.text"] = "Remove the special characters.";
  else if (text) {
    const msg = markdownError(text, "text", "notice", NOTICE_TEXT_MAX);
    if (msg) e["notice.text"] = msg;
  }
  for (const k of ["allow", "day"] as const) {
    const label = v[k].trim();
    if (label.length > NOTICE_LABEL_MAX) e[`notice.${k}`] = `Use ${NOTICE_LABEL_MAX} letters or fewer.`;
    else if (CONTROL.test(v[k])) e[`notice.${k}`] = "Remove the special characters.";
  }
  return e;
}

/** The notice part of the draft save. */
export function toNoticeBody(v: NoticeValues) {
  return { text: v.text.trim(), allow: v.allow.trim(), day: v.day.trim() };
}
