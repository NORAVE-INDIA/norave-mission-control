import { describe, expect, it } from "vitest";

import { aboutText, barWidths, daysRange, pictureOf, kindLabel, listValue, peopleQuery, signupText, toldText, untoldText, whoText } from "./people";

const now = new Date("2026-11-15T09:00:00Z");

describe("people words and addresses", () => {
  it("turns the days chosen into IST ranges, or none", () => {
    expect(daysRange("", now)).toBeNull();
    expect(daysRange("today", now)).toEqual({ from: "2026-11-15", to: "2026-11-15" });
    expect(daysRange("7", now)).toEqual({ from: "2026-11-09", to: "2026-11-15" });
    expect(daysRange("30", now)).toEqual({ from: "2026-10-17", to: "2026-11-15" });
    expect(daysRange("junk", now)).toBeNull();
  });

  it("builds the people query with only what is set", () => {
    expect(peopleQuery({ q: "", list: "", days: "", page: 1, size: 20 }, now)).toBe("page=1&size=20");
    const q = new URLSearchParams(peopleQuery({ q: " 98765 ", list: "product:p1", days: "7", page: 2, size: 50 }, now));
    expect(q.get("q")).toBe("98765");
    expect(q.get("list")).toBe("product:p1");
    expect(q.get("from")).toBe("2026-11-09");
    expect(q.get("page")).toBe("2");
  });

  it("names a list, a person and the told state in plain words", () => {
    expect(listValue({ kind: "collection", id: "c1" })).toBe("collection:c1");
    expect(whoText({ phone: "+91 98765 43210", email: "a@b.c" })).toBe("+91 98765 43210");
    expect(whoText({ phone: "", email: "a@b.c" })).toBe("a@b.c");
    expect(whoText({ phone: "", email: "" })).toBe("No details");
    expect(kindLabel("collection")).toBe("Collection");
    expect(kindLabel("variant")).toBe("Sold out size");
    expect(toldText(null)).toBe("Not told yet");
    expect(toldText("2026-11-12T10:00:00Z")).toBe("Told 12 Nov 2026");
    expect(untoldText(0)).toBe("Everyone is told");
    expect(untoldText(1)).toBe("1 person not told yet");
    expect(untoldText(5)).toBe("5 people not told yet");
  });

  it("sizes the day bars against the busiest day", () => {
    expect(barWidths([{ joins: 0 }, { joins: 5 }, { joins: 10 }])).toEqual([0, 50, 100]);
    expect(barWidths([{ joins: 0 }])).toEqual([0]);
    expect(barWidths([])).toEqual([]);
  });
});

describe("signup words", () => {
  it("names the page someone signed up for every new batch on", () => {
    expect(signupText("home")).toBe("Every new batch, from the home page");
    expect(signupText("our-story")).toBe("Every new batch, from /pages/our-story");
    expect(signupText("")).toBe("");
  });
});

describe("what a person told the welcome", () => {
  const none = { birth_day: 0, birth_month: 0, age_range: "", gender: "", picture: "" };

  it("says each part in words, and Not given for a part left out or not known", () => {
    expect(aboutText({ ...none, birth_day: 29, birth_month: 2, age_range: "25-34", gender: "rather_not_say" })).toEqual({ birthday: "29 February", age: "25 to 34", gender: "Rather not say" });
    expect(aboutText({ ...none, birth_day: 5, age_range: "12-17", gender: "x" })).toEqual({ birthday: "Not given", age: "Not given", gender: "Not given" });
  });

  it("shows the picture the store shows: a NORAVÉ picture, their own photo, Google's, or the initial", () => {
    const own = "https://mc.example/v1/people/p/photo";
    const google = "https://lh3.googleusercontent.com/a/x";
    expect(pictureOf({ about: { ...none, picture: "set:hat" }, photo_url: google }, own)).toBe("/avatars/hat.webp");
    expect(pictureOf({ about: { ...none, picture: "set:../x" }, photo_url: "" }, own)).toBeNull();
    expect(pictureOf({ about: { ...none, picture: "upload" }, photo_url: google }, own)).toBe(own);
    expect(pictureOf({ about: none, photo_url: google }, own)).toBe(google);
    expect(pictureOf({ about: { ...none, picture: "initial" }, photo_url: google }, own)).toBeNull();
  });
});
