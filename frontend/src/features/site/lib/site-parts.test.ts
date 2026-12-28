import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { siteSchema } from "../api/schemas";
import { toAnnouncementForm } from "./announcement-form";
import { toCheckoutForm } from "./checkout-form";
import { toNoticeForm } from "./notice-form";
import { toNotifyForm } from "./notify-form";
import { toBrandForm } from "./brand-form";
import { toFooterForm } from "./footer-form";
import { toForm } from "./home-form";
import { toMenuForm } from "./menu-form";
import { toRedirectForm } from "./redirect-form";
import { changedParts, fieldPart, partNames, partOf, partPreviews, partSummary, readinessPart, readPart, sectionHref, SITE_PARTS, type HubValues } from "./site-parts";

const site = siteSchema.parse({
  brand: { name: "NORAVÉ", tagline: "ESTD 2026" },
  contact: { email: "care@example.com", phone: "", hours: "", questions: [] },
  home: { eyebrow: "", headline: "The **House** of Western Couture", body: "", cta: null, hero: null },
  announcement: { text: "Made in small batches", href: "", on: true },
  nav: [{ label: "Shop", href: "/shop", on: true }, { label: "Old", href: "/old", on: false }],
  redirects: [{ from: "/old", to: "/shop" }],
  readiness: [],
});
const values = (): HubValues => ({ home: toForm(site), brand: toBrandForm(site), announcement: toAnnouncementForm(site), menu: toMenuForm(site), footer: toFooterForm(site), redirects: toRedirectForm(site), emails: 4 });

describe("Site hub parts", () => {
  it("puts every card of the page in exactly one part", () => {
    const src = readFileSync(join(__dirname, "../components/site-editor.tsx"), "utf8") + readFileSync(join(__dirname, "../components/new-store-cards.tsx"), "utf8") + readFileSync(join(__dirname, "../components/season-cards.tsx"), "utf8") + readFileSync(join(__dirname, "../components/women-cards.tsx"), "utf8");
    const onPage = [...src.matchAll(/<section\s+id="([a-z-]+)"\s+aria-labelledby="\1-title"/g)].map((m) => m[1]);
    const inParts = SITE_PARTS.flatMap((p) => p.sections as readonly string[]);
    expect(onPage.length).toBeGreaterThan(10);
    expect(onPage.filter((id) => !inParts.includes(id))).toEqual([]);
    expect(new Set(inParts).size).toBe(inParts.length);
  });

  it("opens a section at its part, and keeps unknown parts out", () => {
    expect(sectionHref("menu")).toBe("/site?part=menu#menu");
    expect(sectionHref("greys")).toBe("/site?part=look#greys");
    expect(sectionHref("nowhere")).toBe("/site");
    expect(partOf("design")).toBe("mode");
    expect(sectionHref("season-lights")).toBe("/site?part=season#season-lights");
    expect(readPart("look")).toBe("look");
    expect(readPart("vault")).toBeNull();
    expect(readPart(null)).toBeNull();
  });

  it("sends each readiness item to the part where it is fixed, and pages to Pages", () => {
    expect(readinessPart("text")).toBe("home");
    expect(readinessPart("contact")).toBe("brand");
    expect(readinessPart("footer")).toBe("menu");
    expect(readinessPart("season")).toBe("season");
    expect(readinessPart("women")).toBe("women");
    expect(readinessPart("pages")).toBeNull();
  });

  it("says what each part holds in plain words", () => {
    const v = values();
    expect(partSummary("home", v)).toBe("The House of Western Couture");
    expect(partSummary("brand", v)).toBe("NORAVÉ, care@example.com");
    expect(partSummary("words", v)).toBe("Announcement: Made in small batches");
    expect(partSummary("menu", v)).toBe("1 menu link, 0 footer links");
    expect(partSummary("redirects", v)).toBe("1 old address leads somewhere new");
    expect(partSummary("emails", v)).toBe("4 emails");
    expect(partSummary("season", v)).toBe("Off, the everyday store");
    expect(partSummary("women", v)).toBe("Off, nobody sees it");
    expect(partSummary("mode", v)).toBe("Open for shoppers");
    expect(partSummary("mode", { ...v, brand: { ...v.brand, design: "everyone" } })).toBe("Open for shoppers, everyone sees the new store");
    expect(partSummary("words", { ...v, announcement: { ...v.announcement, on: false } })).toBe("The announcement bar is off");
    for (const p of SITE_PARTS) expect(partSummary(p.id, v)).not.toMatch(/undefined|—|--/);
  });

  it("names the part of a refused field, so the message says where to look", () => {
    expect(fieldPart("headline")).toBe("home");
    expect(fieldPart("footer.columns.0.links.1.href")).toBe("menu");
    expect(fieldPart("nav")).toBe("menu");
    expect(fieldPart("contact.questions.0.answer")).toBe("brand");
    expect(fieldPart("theme.greys")).toBe("look");
    expect(fieldPart("emails.order_paid.subject")).toBe("emails");
    expect(fieldPart("design")).toBe("mode");
    expect(fieldPart("season.christmas.to")).toBe("season");
    expect(fieldPart("women.nav.0.href")).toBe("women");
    expect(partNames(new Set(["look", "brand"]))).toBe("Brand and contact, Look");
    expect(partNames(new Set(["seo"]))).toBe("Search results");
    expect(partPreviews("menu")).toEqual(["top", "footer"]);
    expect(partPreviews("emails")).toEqual([]);
  });

  it("marks only the parts with unsaved changes", () => {
    const forms = () => ({ form: toForm(site), footer: toFooterForm(site), announcement: toAnnouncementForm(site), notice: toNoticeForm(site), notify: toNotifyForm(site), checkout: toCheckoutForm(site), menu: toMenuForm(site), redirects: toRedirectForm(site), brand: toBrandForm(site) });
    const was = forms();
    expect([...changedParts(forms(), was, false)]).toEqual([]);
    const now = forms();
    now.announcement = { ...now.announcement, text: "Back in stock" };
    now.brand = { ...now.brand, fonts: { ...now.brand.fonts, body: "other" }, mode: { ...now.brand.mode, state: "maintenance" }, season: { ...now.brand.season, look: "christmas" }, women: { ...now.brand.women, title: "For her" } };
    expect([...changedParts(now, was, true)].sort()).toEqual(["emails", "look", "mode", "season", "women", "words"]);
  });
});
