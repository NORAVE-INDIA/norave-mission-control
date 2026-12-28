import { markdownError } from "@/lib/markdown";

import type { Site } from "../api/schemas";

/**
 * The Notify me words (S7e): the button on a product that is not open yet, the line that says how the details are
 * used, and the thank you line; and the same three for a sold out size (G3). Empty means the store's own words. The
 * same limits as the server; errors are keyed by the server's field names.
 */

export const NOTIFY_BUTTON_MAX = 30;
export const NOTIFY_LINE_MAX = 300;
export const NOTIFY_DONE_MAX = 120;

export type NotifyValues = Site["notify"];
export type NotifyErrors = Record<string, string>;

export const NO_NOTIFY: NotifyValues = { button: "", line: "", done: "", size_button: "", size_line: "", size_done: "" };
const KEYS = Object.keys(NO_NOTIFY) as (keyof NotifyValues)[];

export function toNotifyForm(site: Site): NotifyValues {
  return { ...site.notify };
}

export function sameNotify(a: NotifyValues, b: NotifyValues): boolean {
  return KEYS.every((k) => a[k].trim() === b[k].trim());
}

const CONTROL = /[\u0000-\u001f\u007f]/;

export function validateNotify(v: NotifyValues): NotifyErrors {
  const e: NotifyErrors = {};
  for (const k of ["line", "size_line"] as const) {
    if (CONTROL.test(v[k])) e[`notify.${k}`] = "Remove the special characters.";
    else if (v[k].trim()) {
      const msg = markdownError(v[k].trim(), "text", "notify", NOTIFY_LINE_MAX);
      if (msg) e[`notify.${k}`] = msg;
    }
  }
  for (const [k, max] of [["button", NOTIFY_BUTTON_MAX], ["done", NOTIFY_DONE_MAX], ["size_button", NOTIFY_BUTTON_MAX], ["size_done", NOTIFY_DONE_MAX]] as const) {
    if (v[k].trim().length > max) e[`notify.${k}`] = `Use ${max} letters or fewer.`;
    else if (CONTROL.test(v[k])) e[`notify.${k}`] = "Remove the special characters.";
  }
  return e;
}

/** The Notify me part of the draft save. */
export function toNotifyBody(v: NotifyValues): NotifyValues {
  return Object.fromEntries(KEYS.map((k) => [k, v[k].trim()])) as NotifyValues;
}
