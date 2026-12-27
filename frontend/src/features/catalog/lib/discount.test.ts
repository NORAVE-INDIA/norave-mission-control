import { describe, expect, it } from "vitest";

import { codeCovers, codeGives, codeLimits, codeState, codeWho, exampleLine, mailWords, priceWithCode } from "./discount";

describe("code words", () => {
  it("says what a code gives, covers and allows", () => {
    expect(codeGives({ kind: "percent", value: 15 })).toBe("15% off");
    expect(codeGives({ kind: "flat", value: 200 })).toBe("₹200 off");
    expect(codeCovers({ applies_to: "all", target_count: 0 })).toBe("Every product");
    expect(codeCovers({ applies_to: "chosen", target_count: 3 })).toBe("3 products and sizes");
    expect(codeLimits({ max_uses: null, max_per_person: 1 })).toBe("No limit, 1 for each person");
  });

  it("says who a code is for, and whether the bag shows it", () => {
    const c = { for_person: null, first_order_only: false, offered: false, batch_size: null };
    expect(codeWho({ ...c, first_order_only: true, offered: true })).toBe("New shoppers, shown in the bag");
    expect(codeWho(c)).toBe("Everyone");
    expect(codeWho({ ...c, batch_size: 50, first_order_only: true })).toBe("One each, for new shoppers");
    expect(codeWho({ ...c, for_person: { id: "c1", name: "Riya", email: "r@example.com", phone: "", place: "", gone: false, hidden: false } })).toBe("Only for Riya");
  });

  it("knows when a code is on", () => {
    const now = new Date("2026-12-05T10:00:00Z");
    expect(codeState({ active: false, starts_at: null, ends_at: null }, now).label).toBe("Off");
    expect(codeState({ active: true, starts_at: "2026-12-10T00:00:00Z", ends_at: null }, now)).toMatchObject({ on: false });
    expect(codeState({ active: true, starts_at: null, ends_at: "2026-12-01T00:00:00Z" }, now).label).toMatch(/^Ended/);
    expect(codeState({ active: true, starts_at: null, ends_at: null }, now)).toEqual({ label: "On", on: true, kind: "on" });
  });

  it("keeps every price in whole rupees and never below ₹1", () => {
    // 15% of ₹2,499 is ₹374.85: the saving is ₹374, so ₹2,125, never ₹2,124.15.
    expect(priceWithCode({ kind: "percent", value: 15 }, 249900)).toBe(212500);
    expect(exampleLine({ kind: "percent", value: 15 }, 249900, "hat")).toBe("A ₹2,499 hat becomes ₹2,125.");
    expect(priceWithCode({ kind: "flat", value: 500 }, 29900)).toBe(100);
  });
});

describe("the note after a code is kept for a shopper", () => {
  const riya = { id: "c1", name: "Riya Sharma", email: "riya@example.com", phone: "", place: "", gone: false, hidden: false };
  it("names the code, the shopper and the masked address it went to", () => {
    expect(mailWords({ code: "RIYA15", for_person: riya, emailed_to: "r***@example.com", email_problem: "" })).toBe(
      "RIYA15 is emailed to Riya Sharma at r***@example.com, so they know it is waiting for them.",
    );
  });
  it("says plainly when the email did not go, falling back to the email for a nameless shopper", () => {
    expect(mailWords({ code: "RIYA15", for_person: { ...riya, name: "" }, emailed_to: "", email_problem: "x" })).toBe(
      "RIYA15 is saved, but the email to riya@example.com did not go. Let them know yourself.",
    );
  });
});
