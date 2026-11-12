import { describe, expect, it } from "vitest";

import { SECTIONS, sectionAnchor, sectionFor, splitReadiness } from "./readiness";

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
  it("splits required from warnings", () => {
    const r = splitReadiness([
      { code: "A", message: "a", section: "basics", level: "required" },
      { code: "B", message: "b", section: "stock", level: "warning" },
    ]);
    expect(r.required.map((i) => i.code)).toEqual(["A"]);
    expect(r.warnings.map((i) => i.code)).toEqual(["B"]);
  });
});
