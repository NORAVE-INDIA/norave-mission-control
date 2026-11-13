import { describe, expect, it } from "vitest";

import { sameMenu, toMenuBody, validateMenu } from "./menu-form";

const link = (label: string, href: string, on = true, key = label) => ({ key, label, href, on });

describe("menu form", () => {
  it("takes store pages and https addresses, on or off", () => {
    expect(validateMenu([link("Cowboy hats", "/collections/cowboy-hats", false), link("Amazon", "https://www.amazon.in/norave")])).toEqual({});
    expect(validateMenu([])).toEqual({});
  });

  it("refuses what the server refuses, on the same fields", () => {
    const e = validateMenu([link("", "/"), link("a".repeat(25), "javascript:alert(1)"), link("Hats", "//evil.test")]);
    expect(e["nav.0.label"]).toBe("Give the link its text.");
    expect(e["nav.1.label"]).toBe("Keep the link text to 24 characters or fewer.");
    expect(e["nav.1.href"]).toMatch(/page on this store/);
    expect(e["nav.2.href"]).toMatch(/page on this store/);
    expect(validateMenu(Array.from({ length: 7 }, (_, i) => link(`L${i}`, "/", true, `k${i}`))).nav).toBe("Keep the menu to 6 links.");
  });

  it("compares and sends trimmed text in order, keys left out", () => {
    expect(sameMenu([link(" Hats ", "/a", true, "x")], [link("Hats", "/a", true, "y")])).toBe(true);
    expect(sameMenu([link("Hats", "/a"), link("Belts", "/b")], [link("Belts", "/b"), link("Hats", "/a")])).toBe(false);
    expect(sameMenu([link("Hats", "/a", true)], [link("Hats", "/a", false)])).toBe(false);
    expect(toMenuBody([link(" Hats ", " /a ", false)])).toEqual([{ label: "Hats", href: "/a", on: false }]);
  });
});
