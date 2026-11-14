import { describe, expect, it } from "vitest";

import { DEFAULT_GREYS, GREY_SETS, previewGreys } from "./greys";

describe("previewGreys", () => {
  it("adds nothing for neutral or a key not in the list", () => {
    expect(previewGreys(DEFAULT_GREYS, "[x]")).toBe("");
    expect(previewGreys("pink", "[x]")).toBe("");
    expect(previewGreys("", "[x]")).toBe("");
  });
  it("sets the six tokens inside the scope for light, dark and a device in dark mode", () => {
    const css = previewGreys("cool", "[x]");
    expect(css.startsWith("[x]{--brand-grey:#767a7e;")).toBe(true);
    expect(css).toContain(':root[data-theme="dark"] [x]{--brand-grey:#8c9196;');
    expect(css).toContain("@media (prefers-color-scheme: dark){:root:not([data-theme]) [x]{");
    expect(css.split("--muted-foreground:")).toHaveLength(4);
  });
});

describe("GREY_SETS", () => {
  it("has neutral first with today's tokens and unique keys", () => {
    expect(GREY_SETS[0].key).toBe("neutral");
    expect(GREY_SETS[0].light.muted).toBe("#6b6b6b");
    expect(new Set(GREY_SETS.map((g) => g.key)).size).toBe(GREY_SETS.length);
  });
});
