import { describe, expect, it } from "vitest";

import { siteSchema } from "../api/schemas";
import { clampPct, cssPosition, pointInBox, step } from "./focus";
import { EMPTY, goodLink, sameForm, toDraftBody, toForm, validate, type HomeValues } from "./home-form";
import { mapSiteError } from "./errors";
import { ApiError } from "@/lib/api/client";

const ok: HomeValues = { ...EMPTY, headline: "Boots made to last", body: "Hand finished by our makers." };

describe("field limits", () => {
  it("accepts the limits and refuses one more", () => {
    expect(validate({ ...ok, eyebrow: "e".repeat(40), headline: "h".repeat(120), body: "b".repeat(600) })).toEqual({});
    const bad = validate({ ...ok, eyebrow: "e".repeat(41), headline: "h".repeat(121), body: "b".repeat(601), ctaLabel: "c".repeat(31), ctaHref: "/x" });
    expect(bad.eyebrow).toContain("40");
    expect(bad.headline).toContain("120");
    expect(bad.body).toContain("600");
    expect(bad.ctaLabel).toContain("30");
  });
  it("refuses control characters but allows new lines in the body", () => {
    expect(validate({ ...ok, headline: "a\u0007b" }).headline).toBeDefined();
    expect(validate({ ...ok, body: "line one\nline two" })).toEqual({});
  });
});

describe("the button", () => {
  it("is both or none", () => {
    expect(validate({ ...ok, ctaLabel: "Shop", ctaHref: "" }).ctaHref).toContain("link");
    expect(validate({ ...ok, ctaLabel: "", ctaHref: "/shop" }).ctaLabel).toContain("text");
    expect(validate({ ...ok, ctaLabel: "Shop", ctaHref: "/shop" })).toEqual({});
  });
  it.each([
    ["/collections/hats", true],
    ["https://norave.in/boots", true],
    ["javascript:alert(1)", false],
    ["data:text/html,hi", false],
    ["//evil.example", false],
    ["http://norave.in", false],
    ["boots", false],
    ["/a\\b", false],
  ])("link %s is %s", (href, good) => expect(goodLink(href)).toBe(good));
  it("shows a kind message for a bad link", () => {
    expect(validate({ ...ok, ctaLabel: "Go", ctaHref: "javascript:alert(1)" }).ctaHref).toMatch(/https/);
  });
});

describe("focus point", () => {
  it("is a whole number from 0 to 100", () => {
    expect(validate({ ...ok, hero: { assetId: "a", x: 101, y: 50, url: "", alt: "" } }).hero).toBeDefined();
    expect(validate({ ...ok, hero: { assetId: "a", x: 0, y: 100, url: "", alt: "" } })).toEqual({});
    expect(clampPct(140)).toBe(100);
    expect(clampPct(-3)).toBe(0);
    expect(clampPct(Number.NaN)).toBe(50);
    expect(step(98, 1)).toBe(100);
    expect(step(2, -1)).toBe(0);
    expect(cssPosition(50, 60)).toBe("50% 60%");
  });
  it("turns a click into percentages of the box", () => {
    expect(pointInBox(50, 80, { left: 0, top: 0, width: 200, height: 100 })).toEqual({ x: 25, y: 80 });
    expect(pointInBox(500, -5, { left: 0, top: 0, width: 200, height: 100 })).toEqual({ x: 100, y: 0 });
    expect(pointInBox(5, 5, { left: 0, top: 0, width: 0, height: 0 })).toEqual({ x: 50, y: 50 });
  });
});

describe("the form and the save body", () => {
  const site = siteSchema.parse({ home: { eyebrow: "New", headline: "H", body: "B", cta: { label: "Shop", href: "/shop" }, hero: { asset_id: "a1", url: "https://m.test/a.webp", alt: "Hat", focus: { x: 40, y: 60 } } }, draft_revision: 4 });
  it("reads the server's copy", () => {
    expect(toForm(site)).toMatchObject({ ctaLabel: "Shop", hero: { assetId: "a1", x: 40, y: 60, alt: "Hat" } });
  });
  it("sends only the asset and the focus point for the hero, and a null button when empty", () => {
    const body = toDraftBody(toForm(site), 4);
    expect(body.home?.hero).toEqual({ asset_id: "a1", focus: { x: 40, y: 60 } });
    expect(toDraftBody(ok, null)).toMatchObject({ revision: null, home: { cta: null, hero: null } });
  });
  it("ignores surrounding spaces when comparing", () => {
    expect(sameForm({ ...ok, headline: " Boots made to last " }, ok)).toBe(true);
    expect(sameForm({ ...ok, headline: "Other" }, ok)).toBe(false);
  });
});

describe("API errors land on the right field", () => {
  it("uses the field name, then the code", () => {
    expect(mapSiteError(new ApiError(422, "VALIDATION", "x", undefined, { "home.headline": "Too long." })).errors.headline).toBe("Too long.");
    expect(mapSiteError(new ApiError(422, "BAD_LINK", "That link is not allowed.")).errors.ctaHref).toBe("That link is not allowed.");
    expect(mapSiteError(new ApiError(422, "MEDIA_UNUSABLE", "Not ready.")).errors.hero).toBe("Not ready.");
    expect(mapSiteError(new ApiError(500, "INTERNAL", "Broke.")).rest).toBe("Broke.");
  });
});
