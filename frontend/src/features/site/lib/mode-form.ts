import { checkMarkdown, markdownError } from "@/lib/markdown";

/**
 * The store mode (S6f): open, opening soon or back shortly, with the headline and message shoppers see while the
 * store is not open. The same rules as the server (backend internal/site/mode.go), so mistakes show while typing.
 * Errors are keyed by the server's field names.
 */

export const MODE_MAX = { title: 80, body: 300 } as const;

export type ModeState = "open" | "coming_soon" | "maintenance";
export type ModeValues = { state: ModeState; title: string; body: string };

// Every control character, as the server refuses them; the message may still hold line breaks and tabs.
const LINE_CONTROL = /\p{Cc}/u;
const TEXT_CONTROL = /(?![\n\r\t])\p{Cc}/u;

export function toModeState(v: string): ModeState {
  return v === "coming_soon" || v === "maintenance" ? v : "open";
}

export function validateMode(v: ModeValues): Record<string, string> {
  const e: Record<string, string> = {};
  const title = v.title.trim();
  if (LINE_CONTROL.test(v.title)) e["mode.title"] = "Remove the special characters.";
  else if (v.state !== "open" && checkMarkdown(title, "line").visible === 0) e["mode.title"] = "Write the headline shoppers see while the store is closed.";
  else {
    const msg = markdownError(title, "line", "headline", MODE_MAX.title);
    if (msg) e["mode.title"] = msg;
  }
  if (TEXT_CONTROL.test(v.body)) e["mode.body"] = "Remove the special characters.";
  else {
    const msg = markdownError(v.body.trim(), "text", "message", MODE_MAX.body);
    if (msg) e["mode.body"] = msg;
  }
  return e;
}
