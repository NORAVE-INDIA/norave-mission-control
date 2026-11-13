import { describe, expect, it } from "vitest";

import { sameAnnouncement, toAnnouncementBody, validateAnnouncement } from "./announcement-form";

const bar = (text: string, href = "", on = true) => ({ text, href, on });

describe("announcement form", () => {
  it("takes a line with bold and italic, and a store or https link", () => {
    expect(validateAnnouncement(bar("Free shipping on **every** order", "/products/ranch-hat"))).toEqual({});
    expect(validateAnnouncement(bar("Also on *Amazon*", "https://www.amazon.in/norave"))).toEqual({});
    expect(validateAnnouncement(bar("", "", false))).toEqual({});
  });

  it("asks for words when the bar is on or has a link", () => {
    expect(validateAnnouncement(bar("", "", true))["announcement.text"]).toMatch(/Write the line/);
    expect(validateAnnouncement(bar(" ", "/", false))["announcement.text"]).toMatch(/Write the line/);
  });

  it("refuses what the store cannot show, like the server", () => {
    expect(validateAnnouncement(bar("See [hats](/)"))["announcement.text"]).toMatch(/bold and italic only/);
    expect(validateAnnouncement(bar("a".repeat(101)))["announcement.text"]).toBe("Keep the announcement to 100 characters or fewer. This is 101.");
    expect(validateAnnouncement(bar(`**${"a".repeat(100)}**`))).toEqual({});
    expect(validateAnnouncement(bar("Hi", "javascript:alert(1)"))["announcement.href"]).toMatch(/page on this store/);
    expect(validateAnnouncement(bar("Hi", "//evil.test"))["announcement.href"]).toMatch(/page on this store/);
  });

  it("compares and sends trimmed words, and the switch counts as a change", () => {
    expect(sameAnnouncement(bar(" Hi "), bar("Hi"))).toBe(true);
    expect(sameAnnouncement(bar("Hi", "", true), bar("Hi", "", false))).toBe(false);
    expect(sameAnnouncement(bar("", "", true), bar("", "", false))).toBe(false);
    expect(toAnnouncementBody(bar("  Hi ", " / ", false))).toEqual({ text: "Hi", href: "/", on: false });
  });
});
