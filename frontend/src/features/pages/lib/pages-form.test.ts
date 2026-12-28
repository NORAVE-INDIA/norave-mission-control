import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api/client";

import { siteSchema, type Site } from "@/features/site/api/schemas";

import {
  blankPage,
  blankSection,
  byIds,
  cannotAdd,
  kindsFor,
  legacyStarter,
  mainCardOf,
  mainCardPlan,
  mapPagesError,
  newId,
  partnersState,
  setPartnersShown,
  samePages,
  sectionSummary,
  sectionsOf,
  slugError,
  slugify,
  storyReelIds,
  toPagesBody,
  toPagesForm,
  validatePage,
  validateSection,
  withPage,
  withSections,
  womenStarter,
  type PagesValues,
} from "./pages-form";
import { LIMITS, SECTION_KINDS } from "./sections";

const site = (pages: unknown = {}, home: unknown = {}): Site => siteSchema.parse({ home, pages });

describe("newId", () => {
  it("makes a prefixed id the server accepts", () => {
    for (const p of ["p", "s"] as const) expect(newId(p)).toMatch(new RegExp(`^${p}_[a-z2-7]{8}$`));
    expect(newId("s")).not.toBe(newId("s"));
  });
});

describe("slugify", () => {
  it.each([
    ["Our Story", "our-story"],
    ["  Crème brûlée!! ", "creme-brulee"],
    ["a  --  b", "a-b"],
    ["", ""],
    ["x".repeat(80), "x".repeat(60)],
  ])("%j becomes %j", (title, slug) => expect(slugify(title)).toBe(slug));
});

describe("slugError", () => {
  it.each([
    ["our-story", [], null],
    ["shipping-policy", [], null],
    ["a", [], "Use 2 to 60"],
    ["Our-Story", [], "Use 2 to 60"],
    ["a--b", [], "Use 2 to 60"],
    ["contact", [], "already uses"],
    ["pages", [], "already uses"],
    ["women", [], "already uses"],
    ["about", ["about"], "Another page"],
  ])("%j", (slug, others, want) => {
    const got = slugError(slug, others);
    if (want === null) expect(got).toBeNull();
    else expect(got).toContain(want);
  });
});

describe("the section registry", () => {
  it("lists every section type once, with a line of words", () => {
    expect(SECTION_KINDS.map((k) => k.type)).toEqual(["hero", "band", "featured", "products", "trending", "tiles", "lookbook", "door", "journal", "photo", "text", "person", "signup", "document"]);
    for (const k of SECTION_KINDS) expect(k.description.length).toBeGreaterThan(10);
    expect(SECTION_KINDS.filter((k) => k.once).map((k) => k.type)).toEqual(["hero", "trending", "tiles", "lookbook", "door", "journal", "signup", "document"]);
  });
  it("mirrors the server limits", () => {
    expect(LIMITS.pages).toBe(30);
    expect(LIMITS.sections).toBe(20);
  });
});

describe("cannotAdd", () => {
  it("stops a second hero and a twenty first section", () => {
    expect(cannotAdd([blankSection("hero")], "hero")).toMatch(/only one hero/);
    expect(cannotAdd([blankSection("hero")], "text")).toBeNull();
    const full = Array.from({ length: 20 }, () => blankSection("text"));
    expect(cannotAdd(full, "text")).toMatch(/up to 20/);
  });
});

describe("toPagesForm and toPagesBody", () => {
  const doc = {
    home: { sections: [{ id: "s_home0001", type: "hero", headline: "Boots", cta: { label: "Shop", href: "/products" }, hat: true }] },
    list: [{ id: "p_story001", slug: "our-story", title: "Our story", seo: { title: "Story", description: "About us" }, sections: [{ id: "s_photo001", type: "photo", asset_id: "a1", image: "https://m.test/a.webp", alt: "Boot", focus: { x: 30, y: 60 }, caption: "Made well" }] }],
  };
  it("round trips and sends only what a type keeps", () => {
    const v = toPagesForm(site(doc));
    const body = toPagesBody(v);
    expect(body.home.sections[0]).toEqual({ id: "s_home0001", type: "hero", hidden: false, eyebrow: "", headline: "Boots", body: "", cta: { label: "Shop", href: "/products" }, hat: true });
    expect(body.list[0].sections[0]).toEqual({ id: "s_photo001", type: "photo", hidden: false, asset_id: "a1", alt: "Boot", focus: { x: 30, y: 60 }, caption: "Made well" });
    expect(body.list[0].seo).toEqual({ title: "Story", description: "About us" });
  });
  it("drops leftovers of another type and trims", () => {
    const s = { ...blankSection("band"), headline: " leftover ", assetId: "x" };
    expect(toPagesBody({ home: [s], women: [], list: [] }).home.sections[0]).toEqual({ id: s.id, type: "band", hidden: false });
    const t = { ...blankSection("text"), heading: "  Hi  " };
    expect(toPagesBody({ home: [t], women: [], list: [] }).home.sections[0]).toMatchObject({ heading: "Hi", cta: null, align: "left" });
  });
  it("sends a signup's offers box only while it is on (step 15g)", () => {
    const off = { ...blankSection("signup"), offersLabel: "Offers too" };
    expect(toPagesBody({ home: [off], women: [], list: [] }).home.sections[0]).not.toHaveProperty("offers");
    const on = { ...off, offers: true, offersLabel: " Offers too " };
    expect(toPagesBody({ home: [on], women: [], list: [] }).home.sections[0]).toMatchObject({ offers: true, offers_label: "Offers too" });
    const back = toPagesForm(site({ home: { sections: [{ id: "s_sign0001", type: "signup", offers: true, offers_label: "Offers too" }] } }));
    expect(back.home[0]).toMatchObject({ offers: true, offersLabel: "Offers too" });
    expect(validateSection({ ...on, offersLabel: "a".repeat(LIMITS.offersBox + 1) }, 0)["sections.0.offers_label"]).toBeTruthy();
    expect(validateSection({ ...off, offersLabel: "a".repeat(LIMITS.offersBox + 1) }, 0)).toEqual({});
  });
  it("copes with a site that has no pages", () => {
    expect(toPagesForm(site())).toEqual({ home: [], women: [], list: [] });
  });
});

describe("the women's side of the pages", () => {
  const doc = {
    home: { sections: [{ id: "s_door0001", type: "door", heading: "The West in a New *Light*", eyebrow: "", button_label: "Shop women", asset_id: "a1", alt: "Hat", focus: { x: 50, y: 40 } }] },
    women: { sections: [{ id: "s_hero0002", type: "hero", headline: "Hers", body: "", hat: true }, { id: "s_jour0001", type: "journal", heading: "The Journal", view_all: "Read every story" }] },
    list: [{ id: "p_suede001", slug: "suede", title: "Suede", sections: [], story: { on: true, date: "2026-12-18", excerpt: "Soft.", cover: { id: "cover", type: "photo" }, side: "women" } }],
  };
  it("comes back whole when an unrelated page is saved", () => {
    const v = toPagesForm(site(doc));
    const body = toPagesBody(withSections(v, "p_suede001", [blankSection("band")]));
    expect(body.home.sections[0]).toEqual({ id: "s_door0001", type: "door", hidden: false, eyebrow: "", heading: "The West in a New *Light*", button_label: "Shop women", asset_id: "a1", alt: "Hat", focus: { x: 50, y: 40 } });
    expect(body.women.sections).toMatchObject([{ type: "hero", headline: "Hers" }, { type: "journal", heading: "The Journal", view_all: "Read every story" }]);
    expect(body.list[0].story?.side).toBe("women");
  });
  it("edits her front page beside the home page", () => {
    const v = toPagesForm(site(doc));
    expect(sectionsOf(v, "women")).toBe(v.women);
    const next = withSections(v, "women", []);
    expect([next.home.length, next.women.length]).toEqual([1, 0]);
    expect(samePages(v, next)).toBe(false);
    expect(validatePage({ ...v, women: [{ ...blankSection("hero"), headline: "x".repeat(121) }] }, "women")).toHaveProperty(["sections.0.headline"]);
    const refused = new ApiError(400, "VALIDATION", "Look.", undefined, { "pages.women.sections.1.view_all": "Too long", "pages.home.sections.0.alt": "Too long too" });
    expect(mapPagesError(refused, v, "women")).toEqual({ errors: { "sections.1.view_all": "Too long" }, other: ["Too long too"], rest: null });
  });
  it("offers the door only on the home page, and the Journal only on hers, where nothing is featured", () => {
    const types = (page: "home" | "women" | "page") => kindsFor(page, SECTION_KINDS).map((k) => k.type);
    expect(types("home")).toContain("door");
    expect(types("home")).not.toContain("journal");
    expect(types("women")).toContain("journal");
    expect(types("women")).not.toContain("door");
    expect(types("women")).not.toContain("featured");
    expect(types("page")).toContain("featured");
    expect(types("page")).not.toContain("door");
  });
  it("leaves a story for both Journals without a side", () => {
    const both = blankPage("Care", "care");
    both.story.on = true;
    expect(toPagesBody({ home: [], women: [], list: [both] }).list[0].story).not.toHaveProperty("side");
  });
  it("starts her page from what the store shows without sections", () => {
    const start = womenStarter("For women");
    expect(start.map((s) => s.type)).toEqual(["hero", "trending", "lookbook", "products"]);
    expect(start[0]).toMatchObject({ headline: "For women", ctaHref: "/women/shop" });
    expect(sectionSummary(blankSection("door"))).toBe("The way to the women's side");
  });
});

describe("the Journal part of a page", () => {
  it("is left out for a page that never was a story, so an untouched page is never a change", () => {
    expect(toPagesBody({ home: [], women: [], list: [blankPage("Our story", "our-story")] }).list[0]).not.toHaveProperty("story");
  });
  it("refuses an excerpt over the limit", () => {
    const p = blankPage("Hat size", "hat-size");
    p.story.excerpt = "é".repeat(201);
    expect(validatePage({ home: [], women: [], list: [p] }, p.id)).toEqual({ "story.excerpt": "Keep the excerpt to 200 characters or fewer." });
  });
});

describe("samePages", () => {
  it("ignores spaces and picture addresses, notices real changes", () => {
    const a = toPagesForm(site({ list: [{ id: "p_story001", slug: "story", title: "Story", sections: [] }] }));
    expect(samePages(a, withPage(a, "p_story001", { title: " Story " }))).toBe(true);
    expect(samePages(a, withPage(a, "p_story001", { hidden: true }))).toBe(false);
    const p: PagesValues = { home: [{ ...blankSection("photo"), assetId: "a", image: "u1" }], women: [], list: [] };
    expect(samePages(p, { home: [{ ...p.home[0], image: "u2" }], women: [], list: [] })).toBe(true);
    expect(samePages(p, { home: [{ ...p.home[0], assetId: "b" }], women: [], list: [] })).toBe(false);
  });
});

describe("sectionsOf, withSections, withPage, byIds", () => {
  const page = blankPage("Story", "story");
  const v: PagesValues = { home: [blankSection("band")], women: [], list: [page] };
  it("reaches home and a page", () => {
    expect(sectionsOf(v, "home")).toBe(v.home);
    expect(sectionsOf(v, page.id)).toBe(page.sections);
    expect(sectionsOf(v, "nope")).toBeNull();
    expect(withSections(v, "home", []).home).toEqual([]);
    expect(withSections(v, page.id, v.home).list[0].sections).toBe(v.home);
  });
  it("orders by ids and keeps unnamed ones at the end", () => {
    const [a, b, c] = ["text", "band", "trending"].map(blankSection);
    expect(byIds([a, b, c], [c.id, a.id]).map((s) => s.id)).toEqual([c.id, a.id, b.id]);
  });
});

describe("validateSection", () => {
  it("reports each field under its server name", () => {
    const s = { ...blankSection("hero"), headline: "x".repeat(121), ctaLabel: "Shop" };
    const e = validateSection(s, 2);
    expect(e["sections.2.headline"]).toBeTruthy();
    expect(e["sections.2.cta"]).toMatch(/Add the link/);
  });
  it("refuses a javascript link and a half button the other way round", () => {
    expect(validateSection({ ...blankSection("text"), ctaLabel: "Go", ctaHref: "javascript:alert(1)" }, 0)["sections.0.cta.href"]).toMatch(/Use a path/);
    expect(validateSection({ ...blankSection("text"), ctaHref: "/x" }, 0)["sections.0.cta"]).toMatch(/Add the text/);
  });
  it("accepts a clean section and one with no fields", () => {
    expect(validateSection({ ...blankSection("text"), body: "Hello", ctaLabel: "Go", ctaHref: "/products" }, 0)).toEqual({});
    expect(validateSection(blankSection("band"), 0)).toEqual({});
  });
  it("checks the photograph description and focus", () => {
    expect(validateSection({ ...blankSection("photo"), alt: "a".repeat(201) }, 1)["sections.1.alt"]).toBeTruthy();
    expect(validateSection({ ...blankSection("photo"), x: 120 }, 1)["sections.1.focus"]).toBeTruthy();
  });
});

describe("validatePage", () => {
  it("checks the address against the other pages and flags a second hero", () => {
    const a = blankPage("A", "about");
    const b = { ...blankPage("B", "about"), sections: [blankSection("hero"), blankSection("hero")] };
    const e = validatePage({ home: [], women: [], list: [a, b] }, b.id);
    expect(e.slug).toMatch(/Another page/);
    expect(e["sections.1.type"]).toMatch(/only one hero/);
  });
  it("checks lengths and too many sections", () => {
    const p = { ...blankPage("t".repeat(81), "story"), seoTitle: "s".repeat(71), seoDescription: "d".repeat(161), sections: Array.from({ length: 21 }, () => blankSection("band")) };
    const e = validatePage({ home: [], women: [], list: [p] }, p.id);
    expect(Object.keys(e).sort()).toEqual(["sections", "seo.description", "seo.title", "title"]);
  });
  it("gives the home page no title or address to check", () => {
    expect(validatePage({ home: [blankSection("band")], women: [], list: [] }, "home")).toEqual({});
  });
});

describe("mapPagesError", () => {
  const v: PagesValues = { home: [], women: [], list: [blankPage("A", "a"), blankPage("B", "b")] };
  const err = (fields: Record<string, string>) => new ApiError(400, "VALIDATION", "Please check the highlighted fields.", undefined, fields);
  it("puts a refusal on the page being edited and others aside", () => {
    const out = mapPagesError(err({ "pages.list.1.sections.0.headline": "Too long", "pages.list.0.slug": "Taken", "pages.list.1.slug": "Bad" }), v, v.list[1].id);
    expect(out.errors).toEqual({ "sections.0.headline": "Too long", slug: "Bad" });
    expect(out.other).toEqual(["Taken"]);
    expect(out.rest).toBeNull();
  });
  it("maps the home page and a plain error", () => {
    expect(mapPagesError(err({ "pages.home.sections.0.headline": "Needed" }), v, "home").errors).toEqual({ "sections.0.headline": "Needed" });
    expect(mapPagesError(err({ "pages.home.sections": "Too many" }), v, "home").errors).toEqual({ sections: "Too many" });
    expect(mapPagesError(err({ "footer.note": "x" }), v, "home").rest).toBe("Please check the highlighted fields.");
    expect(mapPagesError(new Error("boom"), v, "home").rest).toBeTruthy();
  });
});

describe("sectionSummary", () => {
  it("says what each type holds in one line", () => {
    expect(sectionSummary({ ...blankSection("hero"), headline: "Boots **made** to last" })).toBe("Boots made to last");
    expect(sectionSummary(blankSection("hero"))).toBe("No headline yet");
    expect(sectionSummary({ ...blankSection("text"), body: "Words here\nmore" })).toBe("Words here");
    expect(sectionSummary(blankSection("photo"))).toBe("No photograph yet");
    expect(sectionSummary({ ...blankSection("featured") })).toBe("No product chosen yet");
    expect(sectionSummary({ ...blankSection("featured"), productSlug: "belt" })).toBe("belt");
    expect(sectionSummary(blankSection("products"))).toBe("Every product on the store");
  });
});

describe("legacyStarter", () => {
  const home = site({}, { eyebrow: "Autumn", headline: "Boots", body: "Hand", cta: { label: "Shop", href: "/products" }, hero: { asset_id: "a1", url: "https://m.test/a.webp", alt: "Boot", focus: { x: 20, y: 70 } } }).home;
  it("builds hero, trending, featured, products, photo, band in the new home order", () => {
    const out = legacyStarter(home, "classic-belt");
    expect(out.map((s) => s.type)).toEqual(["hero", "trending", "featured", "products", "photo", "band"]);
    expect(out[0]).toMatchObject({ eyebrow: "Autumn", headline: "Boots", ctaHref: "/products", hat: true });
    expect(out[4]).toMatchObject({ assetId: "a1", x: 20, y: 70, alt: "Boot" });
    expect(out[2].productSlug).toBe("classic-belt");
    expect(new Set(out.map((s) => s.id)).size).toBe(out.length);
  });
  it("leaves out the photograph and the featured product when there are none", () => {
    const out = legacyStarter({ ...home, hero: null }, null);
    expect(out.map((s) => s.type)).toEqual(["hero", "trending", "products", "band"]);
  });
});

describe("products layout and the lookbook section", () => {
  it("reads a missing layout as a grid and saves the choice for a products section only", () => {
    const products = { ...blankSection("products"), layout: "list" as const };
    expect(toPagesBody({ home: [products, blankSection("text")], women: [], list: [] }).home.sections).toMatchObject([{ type: "products", layout: "list" }, { type: "text" }]);
    expect(toPagesBody({ home: [blankSection("text")], women: [], list: [] }).home.sections[0]).not.toHaveProperty("layout");
    const form = toPagesForm(site({ home: { sections: [{ id: "s_aaaa", type: "products", hidden: false }] }, list: [] }));
    expect(form.home[0].layout).toBe("grid");
  });
  it("saves how many pieces and the link words only when set, and reads them back", () => {
    const products = { ...blankSection("products"), count: 12, viewAll: " Every piece " };
    expect(toPagesBody({ home: [products], women: [], list: [] }).home.sections[0]).toMatchObject({ count: 12, view_all: "Every piece" });
    const plain = toPagesBody({ home: [blankSection("products")], women: [], list: [] }).home.sections[0];
    expect(plain).not.toHaveProperty("count");
    expect(plain).not.toHaveProperty("view_all");
    expect(toPagesBody({ home: [{ ...blankSection("text"), count: 4, viewAll: "x" }], women: [], list: [] }).home.sections[0]).not.toHaveProperty("count");
    const form = toPagesForm(site({ home: { sections: [{ id: "s_aaaa", type: "products", hidden: false, count: 4, view_all: "See all" }] }, list: [] }));
    expect([form.home[0].count, form.home[0].viewAll]).toEqual([4, "See all"]);
  });
  it("keeps only the heading of a lookbook section and describes it", () => {
    const look = { ...blankSection("lookbook"), heading: " Worn together ", body: "x" };
    expect(toPagesBody({ home: [look], women: [], list: [] }).home.sections[0]).toEqual({ id: look.id, type: "lookbook", hidden: false, heading: "Worn together" });
    expect(sectionSummary(look)).toBe("Worn together");
    expect(sectionSummary(blankSection("lookbook"))).toBe("Every look you show");
  });
  it("keeps only the heading of a category tiles section, describes it and allows one a page", () => {
    const tiles = { ...blankSection("tiles"), heading: " Shop by category ", body: "x" };
    expect(toPagesBody({ home: [tiles], women: [], list: [] }).home.sections[0]).toEqual({ id: tiles.id, type: "tiles", hidden: false, heading: "Shop by category" });
    expect(toPagesBody({ home: [{ ...tiles, viewAll: " Every piece " }], women: [], list: [] }).home.sections[0]).toMatchObject({ view_all: "Every piece" });
    expect(sectionSummary(blankSection("tiles"))).toBe("A tile for each category");
    expect(cannotAdd([blankSection("tiles")], "tiles")).toBeTruthy();
  });
  it("keeps the signup words and the featured button text, and allows one signup a page", () => {
    const signup = { ...blankSection("signup"), heading: " Hear first ", body: " When a batch opens. ", buttonLabel: " Tell me ", productSlug: "x" };
    expect(toPagesBody({ home: [signup], women: [], list: [] }).home.sections[0]).toEqual({ id: signup.id, type: "signup", hidden: false, heading: "Hear first", body: "When a batch opens.", button_label: "Tell me" });
    expect(sectionSummary(blankSection("signup"))).toBe("Notify me for every new batch");
    expect(cannotAdd([blankSection("signup")], "signup")).toBeTruthy();
    const featured = { ...blankSection("featured"), productSlug: "classic-belt", buttonLabel: "See the belt" };
    expect(toPagesBody({ home: [featured], women: [], list: [] }).home.sections[0]).toMatchObject({ product_slug: "classic-belt", button_label: "See the belt" });
  });

  it("allows one lookbook section a page", () => {
    expect(cannotAdd([blankSection("lookbook")], "lookbook")).toMatch(/only one lookbook/);
  });
});

describe("the Document section", () => {
  const doc = (patch: Partial<ReturnType<typeof blankSection>>) => ({ ...blankSection("document"), heading: "Privacy", body: "Intro.\n\n## What we keep\n\nText.\n\n### Cookies\n\nMore.", ...patch });
  it("takes ## and ### parts and a day", () => {
    expect(validateSection(doc({ updated: "2026-11-16" }), 0)).toEqual({});
  });
  it("refuses a page title heading, a too small heading and a bad day", () => {
    expect(validateSection(doc({ body: "# Privacy\n\nText" }), 0)["sections.0.body"]).toMatch(/page title/);
    expect(validateSection(doc({ body: "#### Tiny\n\nText" }), 0)["sections.0.body"]).toMatch(/small heading/);
    expect(validateSection(doc({ updated: "16/11/2026" }), 0)["sections.0.updated"]).toBe("Use a day like 2026-11-16.");
  });
  it("still refuses headings in a text section", () => {
    expect(validateSection({ ...blankSection("text"), body: "## Part" }, 0)["sections.0.body"]).toMatch(/heading/);
  });
  it("saves the day only for a document, and reads it back", () => {
    const body = toPagesBody({ home: [], women: [], list: [{ ...blankPage("Privacy", "privacy"), sections: [doc({ updated: "2026-11-16" }), { ...blankSection("text"), body: "x", updated: "2026-11-16" }] }] });
    expect(body.list[0].sections[0]).toMatchObject({ type: "document", heading: "Privacy", updated: "2026-11-16" });
    expect(body.list[0].sections[1].updated).toBeUndefined();
    expect(sectionSummary(doc({}))).toBe("Privacy");
  });
});

describe("the Person section", () => {
  const person = (patch: Partial<ReturnType<typeof blankSection>>) => ({ ...blankSection("person"), heading: "Simran Dhindsa", eyebrow: "Partner", ...patch });
  it("takes a name, a role, a few words and a portrait", () => {
    expect(validateSection(person({ body: "Looks after **the makers**.", assetId: "a1", alt: "Simran in the workshop" }), 0)).toEqual({});
  });
  it("names its own limits", () => {
    expect(validateSection(person({ heading: "a".repeat(LIMITS.personName + 1) }), 0)["sections.0.heading"]).toMatch(/name/);
    expect(validateSection(person({ eyebrow: "r".repeat(LIMITS.personRole + 1) }), 0)["sections.0.eyebrow"]).toMatch(/role/);
    expect(validateSection(person({ body: "w".repeat(LIMITS.personWords + 1) }), 0)["sections.0.body"]).toMatch(/words/);
  });
  it("saves only a person's own fields, and sums itself up by name and role", () => {
    const body = toPagesBody({ home: [], women: [], list: [{ ...blankPage("About", "about"), sections: [person({ body: "Hi", caption: "dropped", updated: "2026-11-16", assetId: "a1", alt: "Portrait" })] }] });
    expect(body.list[0].sections[0]).toMatchObject({ type: "person", heading: "Simran Dhindsa", eyebrow: "Partner", body: "Hi", asset_id: "a1", alt: "Portrait" });
    expect(body.list[0].sections[0].caption).toBeUndefined();
    expect(body.list[0].sections[0].updated).toBeUndefined();
    expect(sectionSummary(person({}))).toBe("Simran Dhindsa, Partner");
    expect(sectionSummary(person({ heading: "", eyebrow: "" }))).toBe("No name yet");
  });
});

describe("the partners switch", () => {
  const person = (hidden: boolean) => ({ ...blankSection("person"), hidden });
  const text = blankSection("text");

  it("has nothing to switch on a page without partners", () => {
    expect(partnersState([text])).toBe("none");
  });

  it("is on when every partner shows, off when every one is hidden, mixed otherwise", () => {
    expect(partnersState([text, person(false), person(false)])).toBe("shown");
    expect(partnersState([person(true), person(true)])).toBe("hidden");
    expect(partnersState([person(false), person(true)])).toBe("mixed");
  });

  it("shows or hides every partner at once and leaves other sections and the order alone", () => {
    const before = [text, person(false), { ...text, id: "s_other", hidden: true }, person(true)];
    const off = setPartnersShown(before, false);
    expect(off.map((s) => s.id)).toEqual(before.map((s) => s.id));
    expect(off.filter((s) => s.type === "person").every((s) => s.hidden)).toBe(true);
    expect(off[0].hidden).toBe(false);
    expect(off[2].hidden).toBe(true);
    const on = setPartnersShown(off, true);
    expect(on.filter((s) => s.type === "person").every((s) => !s.hidden)).toBe(true);
    expect(on[2].hidden).toBe(true);
  });
});

describe("mainCardPlan", () => {
  const sec = (id: string, type: string, extra: Record<string, unknown> = {}) => ({ id, type, hidden: false, ...extra });
  const home = (...sections: unknown[]) => site({ home: { sections }, list: [] });

  it("swaps the product of the first featured section that shows, and names the one it replaces", () => {
    const plan = mainCardPlan(home(sec("s_hero0001", "hero"), sec("s_feat0001", "featured", { hidden: true, product_slug: "old-hat" }), sec("s_feat0002", "featured", { product_slug: "black-croc-belt" })), "prairie-hat");
    expect(plan).toMatchObject({ how: "swap", replaced: "black-croc-belt", refused: null });
    expect(plan.values.home.map((s) => s.productSlug)).toEqual(["", "old-hat", "prairie-hat"]);
    expect(mainCardOf(plan.values.home)).toBe("prairie-hat");
  });

  it("says it is the same piece when it already is the main card", () => {
    expect(mainCardPlan(home(sec("s_feat0001", "featured", { product_slug: "belt" })), "belt").how).toBe("same");
  });

  it("switches a switched off main card back on rather than adding a second", () => {
    const plan = mainCardPlan(home(sec("s_feat0001", "featured", { hidden: true, product_slug: "old-hat" })), "belt");
    expect(plan).toMatchObject({ how: "show", replaced: "" });
    expect(plan.values.home).toHaveLength(1);
    expect(plan.values.home[0]).toMatchObject({ hidden: false, productSlug: "belt" });
  });

  it("adds a main card under the hero when the home page has none", () => {
    const plan = mainCardPlan(home(sec("s_band0001", "band"), sec("s_hero0001", "hero"), sec("s_prod0001", "products")), "belt");
    expect(plan.how).toBe("add");
    expect(plan.values.home.map((s) => s.type)).toEqual(["band", "hero", "featured", "products"]);
  });

  it("starts from today's home when the home page is not built yet, so nothing else changes", () => {
    const plan = mainCardPlan(site({ home: { sections: [] }, list: [] }, { headline: "The House" }), "belt");
    expect(plan.values.home[0]).toMatchObject({ type: "hero", headline: "The House" });
    expect(mainCardOf(plan.values.home)).toBe("belt");
  });

  it("refuses to add one to a full home page, and keeps every other page as it is", () => {
    const full = Array.from({ length: LIMITS.sections }, (_, i) => sec(`s_band${String(i).padStart(4, "0")}`, "band"));
    const plan = mainCardPlan(site({ home: { sections: full }, list: [{ id: "p_about001", slug: "about", title: "About", hidden: false, seo: { title: "", description: "" }, sections: [] }] }), "belt");
    expect(plan.refused).toMatch(/most sections/);
    expect(plan.values.list).toHaveLength(1);
  });
});

describe("storyReelIds", () => {
  const sec = (type: string, patch: Record<string, unknown> = {}) => ({ ...blankSection(type), ...patch });

  it("takes a hero without the hat and the Featured sections after it", () => {
    const hero = sec("hero", { hat: false });
    const a = sec("featured");
    const b = sec("featured");
    const rest = sec("products");
    expect([...storyReelIds([hero, a, b, rest, sec("featured")])]).toEqual([hero.id, a.id, b.id]);
  });

  it("takes a run of Featured sections at the top, skipping hidden ones", () => {
    const a = sec("featured");
    const b = sec("featured");
    expect([...storyReelIds([sec("photo", { hidden: true }), a, sec("featured", { hidden: true }), b])]).toEqual([a.id, b.id]);
  });

  it("is empty for a hat hero, a lone hero or anything else first", () => {
    expect(storyReelIds([sec("hero"), sec("featured")]).size).toBe(0);
    expect(storyReelIds([sec("hero", { hat: false }), sec("products")]).size).toBe(0);
    expect(storyReelIds([sec("photo"), sec("featured")]).size).toBe(0);
    expect(storyReelIds([]).size).toBe(0);
  });
});
