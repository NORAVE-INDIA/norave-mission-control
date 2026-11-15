import { markdownError } from "@/lib/markdown";

import type { Site } from "../api/schemas";

/**
 * The Notify me words (S7e): the button on a product that is not open yet, the line that says how the details are
 * used, and the thank you line. Empty means the store's own words. The same limits as the server; errors are keyed by
 * the server's field names.
 */

export const NOTIFY_BUTTON_MAX = 30;
export const NOTIFY_LINE_MAX = 300;
export const NOTIFY_DONE_MAX = 120;

export const NOTIFY_DEFAULTS = {
  button: "Tell me when it opens",
  line: "We use this only to tell you when it opens. Nothing else, and we remove it whenever you ask. You must be 18 or older. [How we keep your details](/pages/privacy).",
  done: "You are on the list. We will tell you when it opens.",
} as const;

export type NotifyValues = { button: string; line: string; done: string };
export type NotifyErrors = Record<string, string>;

export function toNotifyForm(site: Site): NotifyValues {
  const n = site.notify;
  return { button: n.button, line: n.line, done: n.done };
}

export function sameNotify(a: NotifyValues, b: NotifyValues): boolean {
  return a.button.trim() === b.button.trim() && a.line.trim() === b.line.trim() && a.done.trim() === b.done.trim();
}

const CONTROL = /[\u0000-\u001f\u007f]/;

export function validateNotify(v: NotifyValues): NotifyErrors {
  const e: NotifyErrors = {};
  const line = v.line.trim();
  if (CONTROL.test(v.line)) e["notify.line"] = "Remove the special characters.";
  else if (line) {
    const msg = markdownError(line, "text", "notify", NOTIFY_LINE_MAX);
    if (msg) e["notify.line"] = msg;
  }
  for (const [k, max] of [["button", NOTIFY_BUTTON_MAX], ["done", NOTIFY_DONE_MAX]] as const) {
    if (v[k].trim().length > max) e[`notify.${k}`] = `Use ${max} letters or fewer.`;
    else if (CONTROL.test(v[k])) e[`notify.${k}`] = "Remove the special characters.";
  }
  return e;
}

/** The Notify me part of the draft save. */
export function toNotifyBody(v: NotifyValues) {
  return { button: v.button.trim(), line: v.line.trim(), done: v.done.trim() };
}
