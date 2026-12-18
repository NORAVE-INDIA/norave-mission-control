import { describe, expect, it } from "vitest";

import { NAV, activeHref, pageIcon, pinnedItems, placeItems, togglePin } from "./nav";

const HREFS = ["/", "/products", "/site", "/media", "/site#menu", "/site#brand", "/invoices", "/invoices/seller", "/invoices/gst-returns"];

// Every address in the real menu.
const MENU = NAV.flatMap((group) => group.items.flatMap((item) => (item.href ? [item.href] : [])));

describe("activeHref", () => {
  it("keeps Tools lit on either maker page", () => {
    expect(activeHref(MENU, "/tools/qr-code", "")).toBe("/tools");
    expect(activeHref(MENU, "/tools/visiting-card", "")).toBe("/tools");
  });

  it("has one menu item per page, and each page lights only its own item (E6)", () => {
    expect(new Set(MENU).size).toBe(MENU.length);
    for (const href of MENU) {
      const [path, part] = href.split("#");
      expect(activeHref(MENU, path, part ? `#${part}` : "")).toBe(href);
    }
    // Pages under an item light that item; a part of Site lights Site.
    expect(activeHref(MENU, "/site", "#menu")).toBe("/site");
    expect(activeHref(MENU, "/orders/NRV-2001", "")).toBe("/orders");
    expect(activeHref(MENU, "/orders/delivery", "")).toBe("/orders/delivery");
    expect(activeHref(MENU, "/collections/hats", "")).toBe("/collections");
  });

  it("puts every job in the group a partner looks for it in (E6)", () => {
    const group = (title: string) => NAV.find((g) => g.items.some((i) => i.title === title))?.label;
    expect(NAV.map((g) => g.label)).toEqual(["Today", "Sell", "Catalog", "Store look", "Visits", "People", "Money", "Channels", "Settings"]);
    expect(["Orders", "Delivery", "Complaints", "Discounts"].map(group)).toEqual(Array(4).fill("Sell"));
    expect(["Products", "Collections", "Size charts", "Barcodes", "Batches", "Purchase orders", "Reviews"].map(group)).toEqual(Array(7).fill("Catalog"));
    expect(["Site", "Pages", "Media", "Trending", "Lookbook", "Share links"].map(group)).toEqual(Array(6).fill("Store look"));
  });

  it("lights a link to a part of a page on that part, not the page itself", () => {
    expect(activeHref(HREFS, "/site", "#menu")).toBe("/site#menu");
    expect(activeHref(HREFS, "/site", "#brand")).toBe("/site#brand");
  });

  it("lights the page itself for a part with no link of its own", () => {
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

describe("pageIcon", () => {
  const icon = (href: string) => NAV.flatMap((g) => g.items).find((i) => i.href === href)?.icon;
  it("gives a page the icon of its menu item, the closest one for a page under another (E10a)", () => {
    expect(pageIcon("/orders")).toBe(icon("/orders"));
    expect(pageIcon("/products/abc")).toBe(icon("/products"));
    expect(pageIcon("/invoices/seller")).toBe(icon("/invoices/seller"));
    expect(pageIcon("/invoices/seller")).not.toBe(icon("/invoices"));
  });
  it("gives every page in the menu an icon, and none to an address not in it", () => {
    for (const href of MENU.filter((h) => !h.includes("#"))) expect(pageIcon(href), href).toBeDefined();
    expect(pageIcon("/nowhere")).toBeUndefined();
  });
});
