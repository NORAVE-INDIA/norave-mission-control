import { describe, expect, it } from "vitest";

import { slugify } from "./slug";

describe("slugify", () => {
  it("makes lower case hyphenated words", () => {
    expect(slugify("Classic Felt Hat")).toBe("classic-felt-hat");
  });
  it("folds accents and drops odd characters", () => {
    expect(slugify("Café Résumé: Tan!")).toBe("cafe-resume-tan");
    expect(slugify("Boots & Belts")).toBe("boots-and-belts");
  });
  it("collapses spaces and trims hyphens", () => {
    expect(slugify("  --Wide   Brim--  ")).toBe("wide-brim");
  });
  it("cuts a long name to 120 without a trailing hyphen", () => {
    const out = slugify(`${"word ".repeat(40)}end`);
    expect(out.length).toBeLessThanOrEqual(120);
    expect(out.endsWith("-")).toBe(false);
  });
  it("gives empty for nothing usable", () => {
    expect(slugify("!!!")).toBe("");
  });
});
