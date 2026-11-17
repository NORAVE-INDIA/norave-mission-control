import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { siteSchema, type Site } from "../api/schemas";
import { useEmailsSection } from "./use-emails-section";

const kind = (key: string) => ({
  key,
  title: `${key} email`,
  when: "Sent sometimes.",
  default_subject: "Your {brand} note",
  default_body: "Hello,\n\nThank you,\n{brand}",
  placeholders: [{ name: "brand", label: "Brand name", required: false }],
});

function site(emails: Record<string, { subject: string; body: string }> = {}): Site {
  return siteSchema.parse({ seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "" }, brand: { name: "NORAVE", tagline: "" }, home: { eyebrow: "", headline: "Boots", body: "", cta: null, hero: null }, draft_revision: 1, published_version: 1, readiness: [], email_kinds: [kind("invoice"), kind("receipt")], emails });
}

describe("useEmailsSection", () => {
  it("does not hold up a save over saved wording that today's checks refuse, until that wording is edited", () => {
    const { result } = renderHook(() => useEmailsSection(site({ invoice: { subject: "Order {order_id}", body: "Hello" } }), true));
    expect(result.current.dirty).toBe(false);
    expect(result.current.invalid).toBe(false);
    act(() => result.current.change({ ...result.current.values, invoice: { subject: "Order {order_id} again", body: "Hello" } }));
    expect(result.current.invalid).toBe(true);
  });

  it("clears only the refusals of the email being typed in", () => {
    const { result } = renderHook(() => useEmailsSection(site(), true));
    act(() => result.current.refused({ "emails.invoice.body": "Too long.", "emails.receipt.subject": "Too long." }));
    act(() => result.current.change({ ...result.current.values, invoice: { ...result.current.values.invoice, body: "Hello again" } }));
    expect(result.current.errors["emails.invoice.body"]).toBeUndefined();
    expect(result.current.errors["emails.receipt.subject"]).toBe("Too long.");
  });
});
