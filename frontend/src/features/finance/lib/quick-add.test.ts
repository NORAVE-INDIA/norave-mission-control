import { describe, expect, it } from "vitest";

import { guessCategory, lastCategoryOf, matchPayees, usualCategories } from "./quick-add";

const cat = (id: string, name: string) => ({ id, name, input_credit: "yes" });
const categories = [cat("food", "Food and refreshments"), cat("mkt", "Marketing"), cat("soft", "Software and tools"), cat("pro", "Professional fees"), cat("stock", "Stock purchase")];

describe("guessCategory", () => {
  it.each([
    ["Chai and snacks for the shoot", "food"],
    ["Instagram ads", "mkt"],
    ["AWS", "soft"],
    ["Chartered accountant", "pro"],
    ["CA Steel", ""],
    ["Agra leather samples", "stock"],
    ["   ", ""],
  ])("%s", (text, want) => expect(guessCategory(text, categories)).toBe(want));

  it("skips a category this database does not have", () => {
    expect(guessCategory("courier", categories)).toBe("");
  });
});

const list = {
  categories,
  vendors: [{ id: "v1", name: "Agra Leather Works", gstin: "27AAPFU0939F1ZV" }],
  recent: {
    payees: [
      { name: "Agra Leather Works", vendor_id: "v1", category_id: "stock" },
      { name: "Chai Point", vendor_id: "", category_id: "food" },
      { name: "chai point", vendor_id: "", category_id: "food" },
      { name: "Meta", vendor_id: "", category_id: "mkt" },
    ],
    payment_mode: "upi",
  },
};

describe("matchPayees", () => {
  it("puts vendors first with their GSTIN and last category, each name once", () => {
    expect(matchPayees("", list)).toEqual([
      { name: "Agra Leather Works", vendorId: "v1", gstin: "27AAPFU0939F1ZV", categoryId: "stock" },
      { name: "Chai Point", vendorId: "", gstin: "", categoryId: "food" },
      { name: "Meta", vendorId: "", gstin: "", categoryId: "mkt" },
    ]);
  });

  it("matches what is typed and hides an exact match", () => {
    expect(matchPayees("cha", list).map((p) => p.name)).toEqual(["Chai Point"]);
    expect(matchPayees("chai point", list)).toEqual([]);
  });
});

describe("lastCategoryOf and usualCategories", () => {
  it("finds the last category by vendor, else by name", () => {
    expect(lastCategoryOf("Renamed", "v1", list)).toBe("stock");
    expect(lastCategoryOf(" META ", "", list)).toBe("mkt");
    expect(lastCategoryOf("Someone new", "", list)).toBe("");
  });

  it("puts the most used categories first, a tie in their own order", () => {
    expect(usualCategories(list, 2).map((c) => c.id)).toEqual(["food", "mkt"]);
  });
});
