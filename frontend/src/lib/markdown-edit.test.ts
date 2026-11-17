import { describe, expect, it } from "vitest";

import { type Edit, linkEdit, listEdit, wrapEdit } from "./markdown-edit";

/** The text after the edit, with the selection shown as [ and ]. */
function after(value: string, e: Edit): string {
  const v = value.slice(0, e.from) + e.insert + value.slice(e.to);
  return v.slice(0, e.selStart) + "[" + v.slice(e.selStart, e.selEnd) + "]" + v.slice(e.selEnd);
}

describe("bold and italic", () => {
  it("wraps the selected words, leaving out a space taken by a double click", () => {
    const v = "Made with care today";
    expect(after(v, wrapEdit(v, 10, 15, "**"))).toBe("Made with **[care]** today");
    expect(after(v, wrapEdit(v, 10, 14, "*"))).toBe("Made with *[care]* today");
  });

  it("takes the marks off when the words already have them", () => {
    expect(after("a **care** b", wrapEdit("a **care** b", 4, 8, "**"))).toBe("a [care] b");
    expect(after("a *care* b", wrapEdit("a *care* b", 3, 7, "*"))).toBe("a [care] b");
    expect(after("a **care** b", wrapEdit("a **care** b", 2, 10, "**"))).toBe("a [care] b");
  });

  it("does not take italic for half of bold", () => {
    expect(after("a **care** b", wrapEdit("a **care** b", 4, 8, "*"))).toBe("a ***[care]*** b");
  });

  it("puts the caret between the marks when nothing is selected", () => {
    expect(after("ab", wrapEdit("ab", 1, 1, "**"))).toBe("a**[]**b");
  });
});

describe("link", () => {
  it("makes the selected words a link and selects the address to type", () => {
    expect(after("See the belt", linkEdit("See the belt", 4, 12))).toBe("See [the belt]([https://])");
  });

  it("makes a selected address the link and selects its words", () => {
    expect(after("Go /products now", linkEdit("Go /products now", 3, 12))).toBe("Go [[link text]](/products) now");
  });

  it("adds a link to fill in when nothing is selected", () => {
    expect(after("Go ", linkEdit("Go ", 3, 3))).toBe("Go [[link text]](https://)");
  });
});

describe("lists", () => {
  const v = "Our pieces\nCowboy hats\nLeather belts\nEnd";
  it("turns the selected lines into a bulleted list", () => {
    expect(after(v, listEdit(v, 12, 30, false))).toBe("Our pieces\n[- Cowboy hats\n- Leather belts]\nEnd");
  });

  it("numbers them, replacing bullets", () => {
    const b = "- Hats\n- Belts";
    expect(after(b, listEdit(b, 0, b.length, true))).toBe("[1. Hats\n2. Belts]");
  });

  it("makes plain lines again when they already are that list", () => {
    const b = "- Hats\n- Belts";
    expect(after(b, listEdit(b, 0, b.length, false))).toBe("[Hats\nBelts]");
  });

  it("starts a list on an empty line with the caret ready to type", () => {
    expect(after("Intro\n", listEdit("Intro\n", 6, 6, false))).toBe("Intro\n- []");
  });
});
