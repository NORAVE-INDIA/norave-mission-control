import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { siteSchema } from "../api/schemas";
import { APP_WORDS, trimApp, validateApp } from "./app-form";

describe("Home Screen app words", () => {
  it("has the server's words, in its order and with its limits", () => {
    const src = readFileSync(join(__dirname, "../../../../../backend/internal/site/app.go"), "utf8");
    const server = [...src.matchAll(/^\t\{"(\w+)", (\d+), "/gm)].map((m) => [m[1], Number(m[2])] as const);
    expect(server.length).toBeGreaterThan(30);
    expect(Object.fromEntries(APP_WORDS.map((w) => [w.key, w.max]))).toEqual(Object.fromEntries(server));
  });

  it("names the word that is too long or odd, counting letters as the server does", () => {
    const words = (w: Record<string, string>) => validateApp({ on: true, words: w });
    expect(words({})).toEqual({});
    expect(words({ later: "É".repeat(24) })).toEqual({});
    expect(words({ later: "a".repeat(25) })["app.later"]).toMatch(/24/);
    expect(words({ share: "Tap\u0007" })["app.share"]).toMatch(/special characters/);
  });

  it("sends every word trimmed, and drops one the card does not have", () => {
    const a = trimApp({ on: true, words: { title: " Close by ", price: "₹1" } });
    expect(a.words.title).toBe("Close by");
    expect(a.words.share).toBe("");
    expect(Object.keys(a.words)).toHaveLength(APP_WORDS.length);
  });

  it("reads off and empty from a site before the card", () => {
    expect(siteSchema.shape.app.parse(undefined)).toEqual({ on: false, words: {} });
    expect(siteSchema.shape.app.parse({ on: true, words: null })).toEqual({ on: true, words: {} });
  });
});
