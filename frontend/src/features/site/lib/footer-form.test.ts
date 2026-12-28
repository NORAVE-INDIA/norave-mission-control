import { describe, expect, it } from "vitest";

import { checkoutSchema, seasonSchema, type Site } from "../api/schemas";
import { sameFooter, toFooterBody, toFooterForm, validateFooter, type FooterValues } from "./footer-form";

const site = (footer: Site["footer"]): Site => ({ home: {}, footer, announcement: { text: "", href: "", on: false }, notice: { text: "", allow: "", day: "" }, notify: { button: "", line: "", done: "", size_button: "", size_line: "", size_done: "" }, checkout: checkoutSchema.parse({}), nav: [], brand: { name: "NORAVE", tagline: "" }, fonts: { heading: "house", body: "inter" }, theme: { greys: "neutral", accent: "red" }, design: "current", app: { on: false, words: {} }, season: seasonSchema.parse({}), frame: { dock_home: "", dock_offers: "", dock_bag: "", search_label: "", search_placeholder: "", promise_1: "", promise_2: "", promise_3: "", promise_4: "", code_arrived: "", stock_low: "", stock_left: "", offer_ends: "", delivery_1: "", delivery_2: "", delivery_3: "", delivery_4: "", delivery_read: "", preorder_promise: "", journal_intro: "", search_names: "" }, emails: {}, email_kinds: [], seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "", ai_training_off: false, feed_off: false }, mode: { state: "open", title: "", body: "" }, redirects: [], pages: { home: { sections: [] }, women: { sections: [] }, list: [] }, contact: { email: "", phone: "", hours: "", questions: [] }, has_unpublished_changes: false, readiness: [], can_edit: true, can_publish: true, women: { state: "off", wall: "moving", nav: [], title: "", description: "" }, women_pieces: 0 });

const good: FooterValues = {
  note: "Made with care.",
  social: [{ key: "a", network: "instagram", href: "https://www.instagram.com/norave.india" }],
  columns: [{ key: "c", title: "Help", links: [{ key: "l", label: "Shipping", href: "/shipping", on: false }] }],
};

describe("footer form", () => {
  it("takes the approved footer", () => {
    expect(validateFooter(good)).toEqual({});
  });

  it("names each mistake by the server's field", () => {
    const e = validateFooter({
      note: "x".repeat(301),
      social: [
        { key: "1", network: "instagram", href: "https://evil.test/instagram.com" },
        { key: "2", network: "amazon", href: "http://amazon.in/norave" },
        { key: "3", network: "instagram", href: "https://instagram.com/b" },
      ],
      columns: [{ key: "c", title: " ", links: [{ key: "l", label: "", href: "javascript:alert(1)", on: true }] }],
    });
    expect(Object.keys(e).sort()).toEqual([
      "footer.columns.0.links.0.href",
      "footer.columns.0.links.0.label",
      "footer.columns.0.title",
      "footer.note",
      "footer.social.0",
      "footer.social.1",
      "footer.social.2",
    ]);
    expect(e["footer.social.2"]).toBe("Instagram is in the list twice.");
  });

  it("compares by what it says, not by row keys or spaces", () => {
    const moved = { ...good, note: " Made with care. ", social: [{ ...good.social[0], key: "z" }] };
    expect(sameFooter(good, moved)).toBe(true);
    expect(sameFooter(good, { ...good, columns: [{ ...good.columns[0], links: [{ ...good.columns[0].links[0], on: true }] }] })).toBe(false);
  });

  it("round trips through the server shape", () => {
    const body = toFooterBody(good);
    expect(body.columns[0].links[0]).toEqual({ label: "Shipping", href: "/shipping", on: false });
    expect(sameFooter(toFooterForm(site(body)), good)).toBe(true);
  });
});
