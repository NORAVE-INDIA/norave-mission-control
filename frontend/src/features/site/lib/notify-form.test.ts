import { describe, expect, it } from "vitest";

import { NOTIFY_BUTTON_MAX, NOTIFY_DONE_MAX, NOTIFY_LINE_MAX, NO_NOTIFY, sameNotify, toNotifyBody, validateNotify } from "./notify-form";

describe("Notify me words", () => {
  it("trims what is saved", () => {
    expect(toNotifyBody({ ...NO_NOTIFY, button: " Tell me ", line: " Hi ", size_done: " Thanks " })).toEqual({ ...NO_NOTIFY, button: "Tell me", line: "Hi", size_done: "Thanks" });
    expect(sameNotify({ ...NO_NOTIFY, button: "a " }, { ...NO_NOTIFY, button: "a" })).toBe(true);
    expect(sameNotify({ ...NO_NOTIFY, size_line: "a" }, NO_NOTIFY)).toBe(false);
  });

  it("checks the same limits as the server", () => {
    expect(validateNotify(NO_NOTIFY)).toEqual({});
    expect(validateNotify({ ...NO_NOTIFY, button: "a".repeat(NOTIFY_BUTTON_MAX + 1) })["notify.button"]).toBeDefined();
    expect(validateNotify({ ...NO_NOTIFY, line: "a".repeat(NOTIFY_LINE_MAX + 1) })["notify.line"]).toBeDefined();
    expect(validateNotify({ ...NO_NOTIFY, done: "a".repeat(NOTIFY_DONE_MAX + 1) })["notify.done"]).toBeDefined();
    expect(validateNotify({ ...NO_NOTIFY, line: "[x](javascript:alert(1))" })["notify.line"]).toBeDefined();
    expect(validateNotify({ ...NO_NOTIFY, button: "Hi\u0007" })["notify.button"]).toBe("Remove the special characters.");
    expect(validateNotify({ ...NO_NOTIFY, size_line: "a".repeat(NOTIFY_LINE_MAX + 1), size_button: "a".repeat(NOTIFY_BUTTON_MAX + 1) })).toMatchObject({ "notify.size_line": expect.any(String), "notify.size_button": expect.any(String) });
  });
});
