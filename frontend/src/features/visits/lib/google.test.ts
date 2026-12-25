import { describe, expect, it } from "vitest";

import { googleResultsHref, googleState, listOf, placeWords, storePageHref } from "./google";

const base = { connected: true, since: "2026-12-01", through: "2026-12-21", problem: "", clicks: 1, shown: 9, place: 2, by_name: 0, by_need: 0, private: 9, days: [{ day: "2026-12-21", clicks: 1, shown: 9, ai_shown: null }], searches: [], pages: [] };

describe("google search helpers", () => {
  it("picks the page's face", () => {
    expect(googleState(undefined)).toBe("numbers");
    expect(googleState({ ...base, connected: false, through: "" })).toBe("connect");
    expect(googleState({ ...base, through: "" })).toBe("waiting");
    expect(googleState({ ...base, days: [] })).toBe("outside");
    expect(googleState({ ...base, shown: 0 })).toBe("quiet");
    expect(googleState(base)).toBe("numbers");
    // Old numbers stay on screen after the key is taken out.
    expect(googleState({ ...base, connected: false })).toBe("numbers");
  });

  it("links only store paths, with every odd letter made safe", () => {
    expect(storePageHref("https://store.example/", "/products/x")).toBe("https://store.example/products/x");
    expect(storePageHref("https://store.example", "/")).toBe("https://store.example/");
    expect(storePageHref("https://store.example", "/a b?c#d")).toBe("https://store.example/a%20b%3Fc%23d");
    expect(storePageHref("https://store.example", "help.store.example/x")).toBeNull();
    expect(storePageHref("https://store.example", "javascript:alert(1)")).toBeNull();
    expect(googleResultsHref("hat & boots")).toBe("https://www.google.com/search?q=hat+%26+boots");
  });

  it("says a place and picks a list", () => {
    expect(placeWords(3.44)).toBe("3.4");
    expect(placeWords(0)).toBe("None");
    expect(listOf("pages")).toBe("pages");
    expect(listOf("junk")).toBe("searches");
  });
});
