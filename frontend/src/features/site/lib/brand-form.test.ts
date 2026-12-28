import { describe, expect, it } from "vitest";

import { seasonSchema, womenSchema } from "../api/schemas";
import { goodPhone, sameBrand, toBrandBody, validateBrand, type BrandValues } from "./brand-form";
import { toWomenForm } from "./women-form";

const blank: BrandValues = { name: "NORAVE", tagline: "", email: "", phone: "", hours: "", questions: [], fonts: { heading: "house", body: "inter" }, theme: { greys: "neutral", accent: "red" }, design: "current", frame: { dock_home: "", dock_offers: "", dock_bag: "", search_label: "", search_placeholder: "", promise_1: "", promise_2: "", promise_3: "", promise_4: "", code_arrived: "", stock_low: "", stock_left: "", offer_ends: "", delivery_1: "", delivery_2: "", delivery_3: "", delivery_4: "", delivery_read: "", preorder_promise: "", journal_intro: "", search_names: "" }, app: { on: false, words: {} }, seo: { title: "NORAVE", template: "%s | NORAVE", description: "", aiTrainingOff: false, feedOff: false }, mode: { state: "open", title: "", body: "" }, season: seasonSchema.parse({}), women: toWomenForm(womenSchema.parse({})) };

describe("brand and contact form", () => {
  it("accepts a name alone, and a full set of details", () => {
    expect(validateBrand(blank)).toEqual({});
    const full = { ...blank, tagline: "ESTD 2026", email: "care@example.com", phone: "+91 98765 43210", hours: "Monday to Saturday, 10 AM to 6 PM IST", questions: [{ question: "Do you deliver?", answer: "Yes." }] };
    expect(validateBrand(full)).toEqual({});
  });

  it("asks for the name and refuses long lines", () => {
    expect(validateBrand({ ...blank, name: "  " })["brand.name"]).toMatch(/Give the store its name/);
    expect(validateBrand({ ...blank, tagline: "a".repeat(41) })["brand.tagline"]).toMatch(/40 characters/);
    // An emoji is one letter, as the server counts it.
    expect(validateBrand({ ...blank, tagline: "\u{1F920}".repeat(21) })).toEqual({});
  });

  it("refuses an email or phone that cannot be used", () => {
    const e = validateBrand({ ...blank, email: "care at example", phone: "12345" });
    expect(e["contact.email"]).toMatch(/email address/);
    expect(e["contact.phone"]).toMatch(/8 to 15 digits/);
    expect(goodPhone("+91 98765 43210")).toBe(true);
    expect(goodPhone("98-765-43210")).toBe(false);
  });

  it("wants both halves of a question, and drops an empty row", () => {
    const e = validateBrand({ ...blank, questions: [{ question: "Do you deliver?", answer: " " }, { question: "", answer: "Yes." }] });
    expect(Object.keys(e).sort()).toEqual(["contact.questions.0.answer", "contact.questions.1.question"]);
    expect(toBrandBody({ ...blank, questions: [{ question: " Why? ", answer: "So." }, { question: "", answer: " " }] }).contact.questions).toEqual([{ question: "Why?", answer: "So." }]);
  });

  it("ignores surrounding spaces when comparing and saving", () => {
    expect(sameBrand(blank, { ...blank, name: " NORAVE " })).toBe(true);
    expect(sameBrand(blank, { ...blank, email: "a@b.co" })).toBe(false);
    expect(toBrandBody({ ...blank, phone: " +91  98765 43210 " }).contact.phone).toBe("+91 98765 43210");
  });

  it("keeps the blanks the store fills in on the piece notes", () => {
    const e = validateBrand({ ...blank, frame: { ...blank.frame, stock_left: "Only a few left", offer_ends: "Offer ends soon" } });
    expect(e["frame.stock_left"]).toMatch(/Keep \{count\} in the words/);
    expect(e["frame.offer_ends"]).toMatch(/Keep \{date\} in the words/);
    expect(validateBrand({ ...blank, frame: { ...blank.frame, stock_low: "Almost gone", stock_left: "{count} remain", offer_ends: "Until {date}" } })).toEqual({});
  });

  it("reads the other names for a piece as the server does (G1)", () => {
    const names = (search_names: string) => validateBrand({ ...blank, frame: { ...blank.frame, search_names } })["frame.search_names"];
    for (const ok of ["", "hat: topi, cap", "hat: topi, cap; wallet: purse;"]) expect(names(ok), ok).toBeUndefined();
    for (const bad of ["topi", "hat:", "hat: , ", "hat topi; wallet: purse", "hat: topi: cap"]) expect(names(bad), bad).toMatch(/a colon, then its other names/);
  });

  it("lets the pre-order promise run to 120 characters while the other words keep 40 (U6)", () => {
    expect(validateBrand({ ...blank, frame: { ...blank.frame, preorder_promise: "a".repeat(120), journal_intro: "a".repeat(160) } })).toEqual({});
    expect(validateBrand({ ...blank, frame: { ...blank.frame, journal_intro: "a".repeat(161) } })["frame.journal_intro"]).toMatch(/160 char/);
    expect(validateBrand({ ...blank, frame: { ...blank.frame, preorder_promise: "a".repeat(121) } })["frame.preorder_promise"]).toMatch(/120 characters/);
    expect(validateBrand({ ...blank, frame: { ...blank.frame, stock_low: "a".repeat(41) } })["frame.stock_low"]).toMatch(/40 characters/);
  });
});
