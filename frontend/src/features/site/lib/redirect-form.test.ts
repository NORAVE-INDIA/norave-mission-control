import { describe, expect, it } from "vitest";

import { redirectPath, sameRedirects, toRedirectBody, validateRedirects, type RedirectValues } from "./redirect-form";

const r = (from: string, to: string, key = from) => ({ key, from, to });

describe("redirects form", () => {
  it("takes a renamed product and an outside page", () => {
    expect(validateRedirects([r("/products/old-belt/", "/products/classic-leather-belt"), r("/amazon", "https://www.amazon.in/stores/NORAVE")])).toEqual({});
  });

  it("matches old addresses the way the server does", () => {
    expect(redirectPath(" /products/old/ ")).toBe("/products/old");
    expect(redirectPath("/Products//Old/")).toBe("/products/old");
    for (const bad of ["/", "x", "//evil.test", "/a?b=1", "/a b", "/a#b"]) expect(redirectPath(bad)).toBeNull();
  });

  it("names each mistake by the server's field", () => {
    const e = validateRedirects([r("/", "/contact"), r("/a", "javascript:alert(1)"), r("/b", "/b/"), r("/c", "/d"), r("/d", "/e"), r("/c/", "/x")]);
    expect(e["redirects.0.from"]).toMatch(/home page cannot/);
    expect(e["redirects.1.to"]).toMatch(/page on this store/);
    expect(e["redirects.2.to"]).toBe("An address cannot lead to itself.");
    expect(e["redirects.3.to"]).toMatch(/\/d is itself redirected/);
    expect(e["redirects.5.from"]).toBe("This old address is in the list twice.");
  });

  it("catches loops through a query or fragment and leaves empty rows out", () => {
    const e = validateRedirects([r("/products/old", "/products/old?ref=1"), r("/a", "/b#x"), r("/b", "/c"), r("", "", "blank")]);
    expect(e["redirects.0.to"]).toBe("An address cannot lead to itself.");
    expect(e["redirects.1.to"]).toMatch(/\/b is itself redirected/);
    expect(e["redirects.3.from"]).toBeUndefined();
    expect(toRedirectBody([r("", "", "blank"), r("/x", "/contact")])).toEqual([{ from: "/x", to: "/contact" }]);
  });

  it("compares by what it says and saves trimmed", () => {
    const a: RedirectValues = [r("/a", "/b", "k1")];
    expect(sameRedirects(a, [r(" /a ", "/b ", "k2")])).toBe(true);
    expect(toRedirectBody([r(" /a ", " /b ")])).toEqual([{ from: "/a", to: "/b" }]);
  });
});
