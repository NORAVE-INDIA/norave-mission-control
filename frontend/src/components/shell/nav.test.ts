import { describe, expect, it } from "vitest";

import { NAV, activeHref, pinnedItems, placeItems, togglePin } from "./nav";

const HREFS = ["/", "/products", "/site", "/media", "/site#menu", "/site#brand", "/invoices", "/invoices/seller", "/invoices/gst-returns"];

describe("activeHref", () => {
  it("keeps Tools lit on either maker page", () => {
    const hrefs = NAV.flatMap((group) => group.items.flatMap((item) => item.href ? [item.href] : []));
    expect(activeHref(hrefs, "/tools/qr-code", "")).toBe("/tools");
    expect(activeHref(hrefs, "/tools/visiting-card", "")).toBe("/tools");
  });

  it("lights the part of Site content the person opened, not Site content itself", () => {
    expect(activeHref(HREFS, "/site", "#menu")).toBe("/site#menu");
    expect(activeHref(HREFS, "/site", "#brand")).toBe("/site#brand");
  });

  it("lights Site content for the page itself or a part with no link of its own", () => {
    expect(activeHref(HREFS, "/site", "")).toBe("/site");
    expect(activeHref(HREFS, "/site", "#home")).toBe("/site");
  });

  it("lights Seller details, not Invoices, on the seller page; Invoices on its own pages", () => {
    expect(activeHref(HREFS, "/invoices/seller", "")).toBe("/invoices/seller");
    expect(activeHref([...HREFS, "/ai-bots"], "/ai-bots/words_brief", "")).toBe("/ai-bots"); // a bot page lights AI bots
    expect(activeHref(HREFS, "/invoices/gst-returns", "")).toBe("/invoices/gst-returns");
    expect(activeHref(HREFS, "/invoices", "")).toBe("/invoices");
    expect(activeHref(HREFS, "/invoices/123", "")).toBe("/invoices");
  });

  it("lights the page and pages under it, and the dashboard only on its own", () => {
    expect(activeHref(HREFS, "/media", "")).toBe("/media");
    expect(activeHref(HREFS, "/products/abc", "")).toBe("/products");
    expect(activeHref(HREFS, "/", "")).toBe("/");
    expect(activeHref(HREFS, "/orders", "")).toBeUndefined();
  });
});

describe("pinnedItems", () => {
  const groups = [
    { label: "Sales", items: [{ title: "Orders", icon: NAV[0].items[0].icon, href: "/orders" }, { title: "Soon", icon: NAV[0].items[0].icon }] },
    { label: "Money", items: [{ title: "Expenses", icon: NAV[0].items[0].icon, href: "/expenses" }] },
  ];
  it("keeps the pin order and leaves out pages the person cannot see or that do not exist", () => {
    expect(pinnedItems(groups, ["/expenses", "/vault", "/orders", "/gone"]).map((i) => i.title)).toEqual(["Expenses", "Orders"]);
    expect(pinnedItems(groups, [])).toEqual([]);
  });
});

describe("placeItems and togglePin", () => {
  const icon = NAV[0].items[0].icon;
  const groups = [{ label: "All", items: ["/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h", "/i", "/j"].map((href) => ({ title: href, icon, href })) }];
  it("shows a pinned item with news in Pinned only, and the rest of the news in New", () => {
    const p = placeItems(groups, ["/b"], ["/c", "/b"]);
    expect(p.pinned.map((i) => i.href)).toEqual(["/b"]);
    expect(p.fresh.map((i) => i.href)).toEqual(["/c"]);
    expect([...p.away]).toEqual(["/b", "/c"]);
  });
  it("pins last, unpins, refuses a ninth, and drops pins the person cannot see", () => {
    expect(togglePin(groups, ["/a"], "/b")).toEqual(["/a", "/b"]);
    expect(togglePin(groups, ["/a", "/b"], "/a")).toEqual(["/b"]);
    const eight = ["/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h"];
    expect(togglePin(groups, eight, "/i")).toBeNull();
    expect(togglePin(groups, [...eight.slice(0, 7), "/vault"], "/i")).toEqual([...eight.slice(0, 7), "/i"]);
  });
});
