import { describe, expect, it } from "vitest";

import { siteSchema } from "../api/schemas";
import { emailLetters, isDefault, sameEmails, toEmailsBody, toEmailsForm, validateEmails } from "./emails-form";

export const KIND = {
  key: "invoice",
  title: "Invoice email",
  when: "Sent when you email an invoice.",
  default_subject: "Your {brand} invoice {invoice_number}",
  default_body: "Hello {customer_name},\n\nYour invoice {invoice_number} is attached.\n\nThank you,\n{brand}",
  placeholders: [
    { name: "customer_name", label: "Customer name", required: false },
    { name: "invoice_number", label: "Invoice number", required: false },
    { name: "brand", label: "Brand name", required: false },
  ],
};

const site = (emails: Record<string, { subject: string; body: string }> = {}) => siteSchema.parse({ home: {}, email_kinds: [KIND], emails });
const err = (subject: string, body: string) => validateEmails({ invoice: { subject, body } }, [KIND]);

describe("emails form", () => {
  it("starts from the words a customer would get", () => {
    expect(toEmailsForm(site()).invoice).toEqual({ subject: KIND.default_subject, body: KIND.default_body });
    expect(toEmailsForm(site({ invoice: { subject: "Hi", body: "Own words" } })).invoice).toEqual({ subject: "Hi", body: "Own words" });
  });

  it("an untouched default is no change, and spaces do not count", () => {
    const a = toEmailsForm(site());
    expect(sameEmails(a, toEmailsForm(site()))).toBe(true);
    expect(sameEmails(a, { invoice: { ...a.invoice, body: `  ${a.invoice.body}\n` } })).toBe(true);
    expect(sameEmails(a, { invoice: { ...a.invoice, body: "Other" } })).toBe(false);
    expect(isDefault(KIND, a.invoice)).toBe(true);
    expect(isDefault(KIND, { ...a.invoice, subject: "x" })).toBe(false);
  });

  it("sends every kind with its trimmed words", () => {
    expect(toEmailsBody({ invoice: { subject: " Hi ", body: "Body\n" } })).toEqual({ invoice: { subject: "Hi", body: "Body" } });
  });

  it("the default passes its own rules", () => {
    expect(validateEmails(toEmailsForm(site()), [KIND])).toEqual({});
  });

  it("counts a detail as one letter", () => {
    expect(emailLetters("{customer_name}{brand}", KIND, "subject")).toBe(2);
    expect(emailLetters("Hi {customer_name}", KIND, "body")).toBe(4);
    expect(err("{customer_name}".repeat(30), "x")).toEqual({});
  });

  it("refuses what the server refuses, in the same words", () => {
    expect(err("", "x")["emails.invoice.subject"]).toBe("Write a subject.");
    expect(err("a".repeat(121), "x")["emails.invoice.subject"]).toContain("120");
    expect(err("a\nb", "x")["emails.invoice.subject"]).toContain("one line");
    expect(err("s", "")["emails.invoice.body"]).toBe("Write the email.");
    expect(err("s", "a".repeat(2001))["emails.invoice.body"]).toContain("2000");
    expect(err("s", "# Heading")["emails.invoice.body"]).toContain("heading");
    expect(err("s", "[a](javascript:alert(1))")["emails.invoice.body"]).toContain("link");
    expect(err("s", "[a](https://{customer_name}/x)")["emails.invoice.body"]).toContain("link address");
    expect(err("s", "[{customer_name}](/products)")).toEqual({});
  });

  it("an unknown detail names the ones that work, with their braces and no dashes", () => {
    const m = err("s", "Order {order_id}")["emails.invoice.body"];
    expect(m).toBe("{order_id} is not available in this email. You can fill in: Customer name {customer_name}, Invoice number {invoice_number}, Brand name {brand}.");
    expect(m).not.toMatch(/—|--/);
    expect(err("{nope}", "x")["emails.invoice.subject"]).toContain("{nope}");
    expect(err("{Name} {}", "{x1}")).toEqual({});
  });

  it("a needed detail cannot be dropped", () => {
    const k = { ...KIND, placeholders: [{ name: "code", label: "Login code", required: true }] };
    expect(validateEmails({ invoice: { subject: "s", body: "b" } }, [k])["emails.invoice.body"]).toContain("{code}");
    expect(validateEmails({ invoice: { subject: "s {code}", body: "b" } }, [k])).toEqual({});
  });
});
