import { describe, expect, it } from "vitest";

import { sameNotice, toNoticeBody, validateNotice } from "./notice-form";

describe("notice form", () => {
  it("accepts empty boxes, which use the store's own words", () => {
    expect(validateNotice({ text: "", allow: "", day: "" })).toEqual({});
  });
  it("refuses labels over 30 letters and a sentence over 300", () => {
    const e = validateNotice({ text: "x".repeat(301), allow: "y".repeat(31), day: "Today" });
    expect(e["notice.text"]).toContain("300");
    expect(e["notice.allow"]).toContain("30");
    expect(e["notice.day"]).toBeUndefined();
  });
  it("ignores spaces around the words when comparing and sending", () => {
    expect(sameNotice({ text: " a ", allow: "", day: "" }, { text: "a", allow: "", day: "" })).toBe(true);
    expect(toNoticeBody({ text: " a ", allow: " Allow ", day: "" })).toEqual({ text: "a", allow: "Allow", day: "" });
  });
});
