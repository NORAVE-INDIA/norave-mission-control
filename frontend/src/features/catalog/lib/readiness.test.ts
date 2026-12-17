import { describe, expect, it } from "vitest";

import { GROUPS, grouped, groupOf, itemAnchor, SECTIONS, sectionAnchor, sectionFor, sectionsFor, splitReadiness } from "./readiness";

describe("readiness links", () => {
  it("sends each known code to its section", () => {
    expect(sectionFor({ code: "NO_IMAGE", section: "x" })).toBe("images");
    expect(sectionFor({ code: "NO_PRICE", section: "x" })).toBe("prices");
    expect(sectionFor({ code: "NO_HSN", section: "x" })).toBe("legal");
    expect(sectionFor({ code: "NO_LEGAL_MAKER", section: "x" })).toBe("legal");
    expect(sectionFor({ code: "NO_SEO_DESCRIPTION", section: "x" })).toBe("seo");
  });
  it("uses the server's section for a new code, and Basics for nonsense", () => {
    expect(sectionFor({ code: "NEW_CODE", section: "amazon" })).toBe("amazon");
    expect(sectionFor({ code: "NEW_CODE", section: "nowhere" })).toBe("basics");
  });
  it("has an anchor for every section", () => {
    expect(SECTIONS.map((s) => sectionAnchor(s.id))).toContain("section-variants");
  });
  it("keeps each heading's sections together in page order, and drops what a person may not see", () => {
    // The page lists sections in SECTIONS order under each heading, so a heading's sections must sit side by side.
    expect(SECTIONS.map((s) => s.group).filter((g, i, all) => g !== all[i - 1])).toEqual(GROUPS.map((g) => g.id));
    expect(grouped(sectionsFor(() => false)).find((g) => g.id === "essentials")?.sections.map((s) => s.id)).toEqual(["basics", "images", "variants", "prices"]);
    expect(groupOf("seo").label).toBe("Shopper details");
  });
  it("splits required from warnings", () => {
    const r = splitReadiness([
      { code: "A", message: "a", section: "basics", level: "required" },
      { code: "B", message: "b", section: "stock", level: "warning" },
    ]);
    expect(r.required.map((i) => i.code)).toEqual(["A"]);
    expect(r.warnings.map((i) => i.code)).toEqual(["B"]);
  });
  it("sends In no category to the Where it shows panel, and the rest to their section", () => {
    expect(itemAnchor({ code: "NO_CATEGORY", section: "basics" })).toBe("where-it-shows-panel");
    expect(itemAnchor({ code: "NO_IMAGE", section: "x" })).toBe(sectionAnchor("images"));
  });
});
