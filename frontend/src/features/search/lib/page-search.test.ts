import { describe, expect, it } from "vitest";

import { NAV } from "@/components/shell/nav";

import { fuzzyScore, MIN_SCORE } from "./fuzzy";
import { keyboardOrder, searchPages } from "./page-search";

const all = () => true;
const titles = (rows: { title: string }[]) => rows.map((r) => r.title);

describe("fuzzyScore", () => {
  it("forgives a typo or half a word", () => {
    expect(fuzzyScore("navigaton", ["Navigation"])).toBeGreaterThanOrEqual(MIN_SCORE);
    expect(fuzzyScore("chelsae", ["Classic Chelsea Boot"])).toBeGreaterThanOrEqual(MIN_SCORE);
    expect(fuzzyScore("invo", ["Invoices"])).toBeGreaterThan(0.9);
  });

  it("does not match what is not alike", () => {
    expect(fuzzyScore("wallet", ["Navigation"])).toBeLessThan(MIN_SCORE);
    expect(fuzzyScore("a", ["Audit log"])).toBe(0);
  });

  it("ignores case and accents", () => {
    expect(fuzzyScore("norave", ["NORAVÉ brand"])).toBeGreaterThan(0.9);
  });
});

describe("searchPages", () => {
  it("opens each maker directly and restricts the Maps shortcut to lead managers", () => {
    expect(searchPages("QR code", NAV, all).find((r) => r.title === "Tools")?.children[0]?.href).toBe("/tools/qr-code");
    expect(searchPages("business card", NAV, all).find((r) => r.title === "Tools")?.children[0]?.href).toBe("/tools/visiting-card");
    expect(searchPages("Google Maps scraper", NAV, all).find((r) => r.title === "Tools")?.children[0]?.href).toBe("/tools#google-maps");
    expect(searchPages("Google Maps scraper", NAV, (p) => p !== "leads.manage").flatMap((r) => r.children).some((r) => r.href === "/tools#google-maps")).toBe(false);
  });

  it("finds a menu page by name, with a typo", () => {
    expect(titles(searchPages("invoces", NAV, all))).toContain("Invoices");
  });

  it("finds the dashboard's cards, so a batch question lands on Stock and batches (D6)", () => {
    const dash = searchPages("running low", NAV, all).find((r) => r.title === "Dashboard");
    expect(dash?.children.map((c) => [c.title, c.href])).toContainEqual(["Stock and batches", "/#stock-and-batches"]);
  });

  it("leaves out a dashboard card the person cannot see, so no result points at nothing", () => {
    const noVisits = (p: string) => p !== "analytics.view";
    const dash = searchPages("funnel", NAV, noVisits).find((r) => r.title === "Dashboard");
    expect(dash?.children.map((c) => c.title) ?? []).not.toContain("Store");
    expect(searchPages("funnel", NAV, all).find((r) => r.title === "Dashboard")?.children.map((c) => c.title)).toContain("Store");
  });

  it("finds a card inside a page, nested under its page", () => {
    const site = searchPages("announcement", NAV, all).find((r) => r.title === "Site");
    expect(site?.children.map((c) => c.href)).toEqual(["/site?part=words#announcement"]);
  });

  it("finds a card by its other words", () => {
    const site = searchPages("maintenance", NAV, all).find((r) => r.title === "Site");
    expect(site?.children[0]?.title).toBe("Store mode");
  });

  it("shows a card reached by its page's words and its own once", () => {
    const rows = keyboardOrder([{ rows: searchPages("navigation", NAV, all) }]).flat;
    expect(rows.filter((r) => r.href === "/site?part=menu#menu")).toHaveLength(1);
  });

  it("never shows a page the role may not open", () => {
    const rows = searchPages("vault", NAV, (p) => p !== "vault.view");
    expect(titles(rows)).not.toContain("Vault");
  });

  it("skips pages the person may not open", () => {
    expect(titles(searchPages("expenses", NAV, all))).toContain("Expenses");
    expect(titles(searchPages("expenses", NAV, (p) => p !== "expenses.view"))).not.toContain("Expenses");
  });

  it("finds a card of the page open now that the menu does not list", () => {
    const rows = searchPages("sizes and stock", NAV, all, { path: "/products", parts: [{ id: "stock", title: "Sizes and stock" }] });
    expect(rows.find((r) => r.title === "Products")?.children[0]?.href).toBe("/products#stock");
  });

  it("opens a tab card at its own address", () => {
    const rows = searchPages("journeys", NAV, all);
    expect(rows.find((r) => r.title === "Campaigns")?.children[0]?.href).toBe("/campaigns?tab=journeys");
  });
});
