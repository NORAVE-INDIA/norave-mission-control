import { describe, expect, it } from "vitest";

import { followUpText, leadFacts, ratingText, statusLabel, telHref, webHref, whatsappHref } from "./contact";

describe("lead contact links", () => {
  it("dials the number as written", () => {
    expect(telHref("098765 43210")).toBe("tel:09876543210");
    expect(telHref("+91 98765 43210")).toBe("tel:+919876543210");
    expect(telHref("12")).toBeNull();
  });
  it("opens WhatsApp with the country code", () => {
    expect(whatsappHref("098765 43210")).toBe("https://wa.me/919876543210");
    expect(whatsappHref("98765 43210")).toBe("https://wa.me/919876543210");
    expect(whatsappHref("+91 98765 43210")).toBe("https://wa.me/919876543210");
    expect(whatsappHref("0161 123")).toBeNull();
    expect(whatsappHref("98765 43210", " Hello & welcome ")).toBe("https://wa.me/919876543210?text=Hello%20%26%20welcome");
    expect(whatsappHref("98765 43210", "  ")).toBe("https://wa.me/919876543210");
  });

  it("gives Write it for me only who the lead is and the team's notes", () => {
    expect(leadFacts({ name: "Agra Leather Works", kind: "supplier", category: "Leather goods", notes: " Ask for Ravi. " })).toBe("Business: Agra Leather Works\nKind: Maker or supplier\nCategory: Leather goods\nNotes: Ask for Ravi.");
    expect(leadFacts({ name: "Boot Room", kind: "shop", category: "", notes: "" })).toBe("Business: Boot Room\nKind: Shop");
  });
  it("adds https to a bare web address", () => {
    expect(webHref("kapoor.example")).toBe("https://kapoor.example");
    expect(webHref("http://a.example")).toBe("http://a.example");
    expect(webHref(" ")).toBeNull();
  });
  it("writes the follow up as a calendar day", () => {
    expect(followUpText("2026-11-14")).toBe("14 Nov 2026");
    expect(followUpText("")).toBe("Not set");
  });
  it("says the state and rating in words", () => {
    expect(statusLabel("visiting")).toBe("Visit planned");
    expect(ratingText(4.25, 1204)).toBe("4.3 (1,204)");
    expect(ratingText(null, 5)).toBe("");
  });
});
