import { describe, expect, it } from "vitest";

import { DESCRIPTION_SHOWN, TITLE_SHOWN, crumbs, cutAt, publicUrl, searchPreview } from "./seo";

describe("cutAt", () => {
  it("leaves short text alone and tidies spaces", () => {
    expect(cutAt("  Classic   felt hat ", 60)).toBe("Classic felt hat");
  });
  it("cuts at a word edge with dots, never past the limit", () => {
    const text = "Classic felt hat in tan with a wide brim and a leather band for every day wear in any weather at all";
    const out = cutAt(text, TITLE_SHOWN);
    expect(out.length).toBeLessThanOrEqual(TITLE_SHOWN);
    expect(out.endsWith("...")).toBe(true);
    expect(out).not.toMatch(/\s\.\.\.$/);
  });
  it("cuts a single long word hard", () => {
    expect(cutAt("a".repeat(100), 60)).toHaveLength(60);
  });
});

describe("searchPreview", () => {
  it("uses the fields when set", () => {
    const p = searchPreview({ seoTitle: "Felt hat", seoDescription: "A hat.", name: "Name", description: "Desc" });
    expect(p).toMatchObject({ title: "Felt hat", description: "A hat.", titleFallback: false, descriptionFallback: false });
  });
  it("falls back to the name and the start of the description, and says so", () => {
    const p = searchPreview({ seoTitle: " ", seoDescription: "", name: "Classic felt hat", description: "x".repeat(300) });
    expect(p.title).toBe("Classic felt hat");
    expect(p.titleFallback).toBe(true);
    expect(p.descriptionFallback).toBe(true);
    expect(p.description.length).toBeLessThanOrEqual(DESCRIPTION_SHOWN);
  });
});

describe("addresses", () => {
  it("builds the crumb and link, with a placeholder when the store address is unknown", () => {
    expect(crumbs("https://shop.example.com", "products", "hat")).toBe("shop.example.com › products › hat");
    expect(crumbs(null, "products", "")).toBe("your-store-address › products › web-address");
    expect(publicUrl("https://shop.example.com", "collections", "hats")).toBe("https://shop.example.com/collections/hats");
  });
});
