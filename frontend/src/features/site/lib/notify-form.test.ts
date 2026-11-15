import { describe, expect, it } from "vitest";

import { NOTIFY_BUTTON_MAX, NOTIFY_DEFAULTS, NOTIFY_DONE_MAX, NOTIFY_LINE_MAX, sameNotify, toNotifyBody, validateNotify } from "./notify-form";

describe("Notify me words", () => {
  it("shows the store's own words as defaults and trims what is saved", () => {
    expect(NOTIFY_DEFAULTS.button).toBe("Tell me when it opens");
    expect(NOTIFY_DEFAULTS.line).not.toMatch(/--|—/);
    expect(toNotifyBody({ button: " Tell me ", line: " Hi ", done: " Thanks " })).toEqual({ button: "Tell me", line: "Hi", done: "Thanks" });
    expect(sameNotify({ button: "a ", line: "", done: "" }, { button: "a", line: "", done: "" })).toBe(true);
  });

  it("checks the same limits as the server", () => {
    expect(validateNotify({ button: "", line: "", done: "" })).toEqual({});
    expect(validateNotify({ button: "a".repeat(NOTIFY_BUTTON_MAX + 1), line: "", done: "" })["notify.button"]).toBeDefined();
    expect(validateNotify({ button: "", line: "a".repeat(NOTIFY_LINE_MAX + 1), done: "" })["notify.line"]).toBeDefined();
    expect(validateNotify({ button: "", line: "", done: "a".repeat(NOTIFY_DONE_MAX + 1) })["notify.done"]).toBeDefined();
    expect(validateNotify({ button: "", line: "[x](javascript:alert(1))", done: "" })["notify.line"]).toBeDefined();
    expect(validateNotify({ button: "Hi\u0007", line: "", done: "" })["notify.button"]).toBe("Remove the special characters.");
  });
});
