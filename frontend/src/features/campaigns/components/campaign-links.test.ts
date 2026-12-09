import { describe, expect, it } from "vitest";

import { campaignLink } from "./campaign-links";

const STORE = "https://norave.in";
const on = { id: "d1", code: "WINTER10", state: "on" as const, works: true };

describe("campaignLink", () => {
  it("tags the page with where it is shared and the campaign, and carries a working code", () => {
    expect(campaignLink(STORE, "/shop", "instagram", "winter-drop", on)).toBe(
      "https://norave.in/shop?utm_source=instagram&utm_medium=social&utm_campaign=winter-drop&code=WINTER10",
    );
  });

  it("leaves a code out once it stops working, and keeps the page's own query", () => {
    expect(campaignLink(STORE, "/collections/boots?sort=new", "whatsapp", "winter-drop", { ...on, state: "off", works: false })).toBe(
      "https://norave.in/collections/boots?sort=new&utm_source=whatsapp&utm_medium=chat&utm_campaign=winter-drop",
    );
  });

  it("refuses anything that is not a page of the store", () => {
    for (const bad of ["shop", "//evil.example/x", "https://evil.example/", "/\\evil.example"]) {
      expect(campaignLink(STORE, bad, "other", "winter-drop", null), bad).toBeNull();
    }
  });
});
