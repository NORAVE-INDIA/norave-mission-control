import { describe, expect, it } from "vitest";

import { activeHref } from "./nav";

const HREFS = ["/", "/products", "/site", "/media", "/site#menu", "/site#brand", "/invoices", "/invoices/seller", "/invoices/gst-returns"];

describe("activeHref", () => {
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
