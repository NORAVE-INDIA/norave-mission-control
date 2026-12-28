import { describe, expect, it } from "vitest";

import type { AuditItem } from "../api/schemas";
import { ACTION_OPTIONS, auditFacts, describeAudit, hasDetails } from "./sentence";

function entry(action: string, before: unknown = null, after: unknown = null): AuditItem {
  return { id: "1", created_at: "2026-11-12T10:15:00Z", actor_label: "Simran Dhindsa", action, entity: "staff", entity_id: "x", before, after, ip: null };
}

describe("auditFacts", () => {
  it("sends each entry's who and plain sentence, never the recorded details, and stays under the server's limit", () => {
    const e = entry("team.role_changed", { role: "viewer", email: "a@example.invalid" }, { full_name: "Akash Boparai", role: "admin" });
    const text = auditFacts([e]);
    expect(text).toMatch(/Simran Dhindsa: Changed Akash Boparai's role to admin$/);
    expect(text).not.toContain("a@example.invalid");
    const many = auditFacts(Array.from({ length: 200 }, () => e));
    expect(many.length).toBeLessThanOrEqual(3900);
    expect(many.split("\n").every((l) => l.endsWith("role to admin"))).toBe(true);
  });
});

describe("audit sentences", () => {
  it("names shared visiting-card edits and exposes their before and after values", () => {
    const e = entry("visiting_card.defaults_saved", { shop: "norave.in" }, { shop: "shop.example.com" });
    expect(describeAudit(e)).toBe("Changed the shared visiting card defaults");
    expect(hasDetails(e)).toBe(true);
    expect(ACTION_OPTIONS).toContainEqual({ value: "visiting_card.defaults_saved", label: "Visiting card defaults saved" });
  });

  it("reads a role change like the spec example", () => {
    const e = entry("team.role_changed", { role: "viewer" }, { full_name: "Akash Boparai", role: "admin" });
    expect(describeAudit(e)).toBe("Changed Akash Boparai's role to admin");
  });
  it("names the person from the before side when the after side lacks it", () => {
    expect(describeAudit(entry("team.disabled", { full_name: "Harman Dhindsa" }, { status: "disabled" }))).toBe("Disabled Harman Dhindsa");
    expect(describeAudit(entry("team.enabled", { full_name: "Harman Dhindsa" }))).toBe("Enabled Harman Dhindsa");
  });
  it("says how many barcode labels were printed and where (S17c)", () => {
    expect(describeAudit(entry("labels.printed", null, { name: "Ranch Hat", size: "M Tan", copies: 12, sheet: "a4" }))).toBe(
      "Printed 12 barcode labels for Ranch Hat, M Tan on A4 sticker sheets",
    );
    expect(describeAudit(entry("labels.printed", null, { name: "Ranch Hat", size: "M Tan", copies: 1, sheet: "roll" }))).toBe(
      "Printed 1 barcode label for Ranch Hat, M Tan on the label printer",
    );
  });
  it("says which app a step was approved or refused for (Phase 18, F3a)", () => {
    expect(describeAudit(entry("mcp.approval_approved", null, { app: "Claude Code", step: "Change the barcode" }))).toBe("Approved a step for Claude Code");
    expect(describeAudit(entry("mcp.approval_cancelled", null, { app: "Claude Code" }))).toBe("Did not approve a step for Claude Code");
    expect(describeAudit(entry("mcp.approval_cancelled"))).toBe("Did not approve a step for an app");
  });
  it("falls back kindly when nobody is named", () => {
    expect(describeAudit(entry("team.disabled"))).toBe("Disabled a team member");
  });
  it("covers invites and sign in events", () => {
    expect(describeAudit(entry("team.invited", null, { full_name: "Akash Boparai", role: "owner" }))).toBe("Invited Akash Boparai as owner");
    expect(describeAudit(entry("team.invite_renewed", null, { email: "a@b.co" }))).toBe("Made a new invite link for a@b.co");
    expect(describeAudit(entry("team.password_reset_sent", null, { full_name: "Test Person", email: "t***@b.co" }))).toBe("Emailed Test Person a password reset link");
    expect(describeAudit(entry("auth.signed_in"))).toBe("Signed in");
    expect(describeAudit(entry("auth.sign_in_failed", null, { email: "s***@gmail.com" }))).toBe("Failed sign in for s***@gmail.com");
    expect(describeAudit(entry("auth.sign_in_failed"))).toBe("Failed sign in");
    expect(describeAudit(entry("auth.locked", null, { full_name: "Akash Boparai" }))).toBe("Locked out for 15 minutes after too many wrong tries");
    expect(describeAudit(entry("auth.unlocked", null, { full_name: "Akash Boparai" }))).toBe("Cleared the sign in lock for Akash Boparai");
    expect(describeAudit(entry("auth.unlocked", null, null))).toBe("Cleared a sign in lock");
    expect(describeAudit(entry("auth.2fa_reset", null, { full_name: "Akash Boparai" }))).toBe("Reset the sign in of Akash Boparai");
    expect(describeAudit(entry("auth.login_code_off"))).toBe("Turned their login code off");
    expect(describeAudit(entry("auth.login_code_on"))).toBe("Turned their login code on with a new authenticator");
    expect(describeAudit(entry("team.invite_emailed", null, { full_name: "Akash Boparai" }))).toBe("Emailed the invite link to Akash Boparai");
    expect(describeAudit(entry("auth.password_reset_asked"))).toBe("Asked for a link to choose a new password");
    expect(describeAudit(entry("auth.password_reset"))).toBe("Chose a new password from an emailed link");
    expect(describeAudit(entry("auth.password_changed"))).toBe("Changed their password");
  });
  it("counts devices signed out", () => {
    expect(describeAudit(entry("session.revoked"))).toBe("Signed out a device");
    expect(describeAudit(entry("session.revoked", null, { revoked: 3 }))).toBe("Signed out 3 devices");
  });
  it("covers the media library", () => {
    const up = { filename: "IMG_1.jpg", alt_text: "A brown felt hat", width: 10 };
    expect(describeAudit(entry("media.uploaded", null, up))).toBe("Uploaded A brown felt hat");
    expect(describeAudit(entry("media.uploaded", null, { filename: "IMG_1.jpg", alt_text: " " }))).toBe("Uploaded IMG_1.jpg");
    expect(describeAudit(entry("media.updated", { alt_text: "Old", crops: {} }, { alt_text: "A leather belt", crops: {} }))).toBe(
      "Changed the description or crops of A leather belt",
    );
    expect(describeAudit(entry("media.deleted", { filename: "belt.jpg", alt_text: "A leather belt" }, { deleted: true }))).toBe("Moved A leather belt to the trash");
    expect(describeAudit(entry("media.deleted", { filename: "belt.jpg" }, { deleted: true }))).toBe("Moved belt.jpg to the trash");
    expect(describeAudit(entry("media.restored", { deleted: true }, { deleted: false, filename: "belt.jpg" }))).toBe("Restored belt.jpg");
    expect(describeAudit(entry("media.restored", { deleted: true }, { deleted: false, filename: "belt.jpg", alt_text: "A leather belt" }))).toBe(
      "Restored A leather belt",
    );
    expect(describeAudit(entry("media.restored"))).toBe("Restored an image");
    expect(describeAudit(entry("media.upload_discarded"))).toBe("Discarded an upload");
  });
  it("describes the customer email test and lists it in the filter", () => {
    expect(describeAudit(entry("site.email_test_sent", null, { kind: "invoice", to: "o***@example.com" }))).toBe("Sent a test of a customer email to their own address");
    expect(ACTION_OPTIONS.map((o) => o.value)).toContain("site.email_test_sent");
    expect(describeAudit(entry("campaign.calendar_link_made", { on: false }, { on: true }))).toBe("Made a campaign calendar link for their own calendar");
    expect(describeAudit(entry("campaign.calendar_link_made", { on: true }, { on: true }))).toBe("Made a new campaign calendar link, the old one stopped");
    expect(describeAudit(entry("campaign.calendar_link_removed", { on: true }, { on: false }))).toBe("Turned off their campaign calendar link");
    expect(ACTION_OPTIONS.map((o) => o.value)).toContain("campaign.calendar_link_made");
    expect(describeAudit(entry("campaign.journey_switched", { title: "Win back", on: false }, { title: "Win back", on: true }))).toBe("Switched on the journey Win back");
    expect(describeAudit(entry("campaign.journey_switched", { title: "Win back", on: true }, { title: "Win back", on: false }))).toBe("Switched off the journey Win back");
    const words = { title: "Checkout left behind", subject: "Still yours", body: "b", button_label: "Finish" };
    expect(describeAudit(entry("campaign.journey_saved", { ...words, wait_hours: 3 }, { ...words, wait_hours: 6 }))).toBe("Changed how long the journey Checkout left behind waits");
    expect(describeAudit(entry("campaign.journey_saved", { ...words, wait_hours: 3 }, { ...words, subject: "Kept", wait_hours: 3 }))).toBe("Changed the email of the journey Checkout left behind");
    expect(describeAudit(entry("campaign.journey_saved", { ...words, wait_hours: 3 }, { ...words, subject: "Kept", wait_hours: 6 }))).toBe("Changed the email of the journey Checkout left behind and how long it waits");
    expect(ACTION_OPTIONS.map((o) => o.value)).toContain("campaign.journey_saved");
  });

  it("lists every media action in the filter", () => {
    const values = ACTION_OPTIONS.map((o) => o.value);
    for (const a of ["media.uploaded", "media.updated", "media.deleted", "media.restored", "media.upload_discarded"]) expect(values).toContain(a);
  });
  it("describes Vault and integration actions without any value", () => {
    expect(describeAudit(entry("vault.created", null, { name: "Razorpay key", category: "API" }))).toBe("Added Razorpay key to the Vault");
    expect(describeAudit(entry("vault.revealed", null, { name: "Razorpay key" }))).toBe("Looked at the value of Razorpay key");
    expect(describeAudit(entry("vault.deleted", { name: "Old key" }, null))).toBe("Deleted Old key from the Vault");
    expect(describeAudit(entry("vault.updated"))).toBe("Changed a secret in the Vault");
    expect(describeAudit(entry("integration.saved", null, { integration: "Cloudflare Turnstile" }))).toBe("Saved the Cloudflare Turnstile settings");
    expect(describeAudit(entry("integration.saved", null, { changed: ["email"] }))).toBe("Saved an integration's settings");
    const values = ACTION_OPTIONS.map((o) => o.value);
    for (const a of ["vault.created", "vault.updated", "vault.deleted", "vault.revealed", "integration.saved"]) expect(values).toContain(a);
  });
  it("turns an unknown action into words instead of showing the code", () => {
    expect(describeAudit(entry("catalog.product_published"))).toBe("Catalog product published");
  });
  it("has no em dashes or double dashes", () => {
    expect(describeAudit(entry("anything.at_all"))).not.toMatch(/—|--/);
  });
  it("names the passkey used, added or removed", () => {
    const passkey = { method: "passkey", passkey: "Safari on iPhone" };
    expect(describeAudit(entry("auth.signed_in", null, passkey))).toBe("Signed in with a passkey, Safari on iPhone");
    expect(describeAudit(entry("auth.signed_in", null, { method: "password and code" }))).toBe("Signed in");
    expect(describeAudit(entry("auth.step_up", null, passkey))).toBe("Confirmed with a passkey, Safari on iPhone");
    expect(describeAudit(entry("auth.step_up", null, { method: "code" }))).toBe("Confirmed with a fresh code");
    expect(describeAudit(entry("auth.passkey_added", null, { passkey: "01a252f5-8097-78ee-bc68-5ab994229633", name: "Chrome on Mac" }))).toBe("Added a passkey, Chrome on Mac");
    expect(describeAudit(entry("auth.passkey_removed", { passkey: "01a252f5-8097-78ee-bc68-5ab994229633", name: "Chrome on Mac" }, null))).toBe("Removed a passkey, Chrome on Mac");
    expect(describeAudit(entry("auth.passkey_removed"))).toBe("Removed a passkey");
  });
  it("knows when there is nothing to expand", () => {
    expect(hasDetails(entry("auth.signed_in"))).toBe(false);
    expect(hasDetails(entry("team.role_changed", { role: "viewer" }, null))).toBe(true);
  });
});

describe("catalog sentences", () => {
  const made = (action: string, after: unknown) => entry(action, null, after);
  it("says what happened to a price", () => {
    expect(describeAudit(made("price.set", { skus: ["NRV-HAT-M-TAN"], kind: "regular", price_paise: 149900 }))).toBe("Changed the price of NRV-HAT-M-TAN to ₹1,499");
    expect(describeAudit(made("price.set", { skus: ["A-1", "A-2", "A-3"], kind: "sale", price_paise: 99900, name: "Classic felt hat" }))).toBe("Started a sale on 3 variants of Classic felt hat to ₹999");
  });
  it("says what happened to stock", () => {
    expect(describeAudit(made("stock.adjusted", { sku: "NRV-BELT-32-BLK", delta: 20, stock_on_hand: 25 }))).toBe("Added 20 to the stock of NRV-BELT-32-BLK, now 25");
    expect(describeAudit(made("stock.adjusted", { sku: "NRV-BELT-32-BLK", delta: -3 }))).toBe("Removed 3 from the stock of NRV-BELT-32-BLK");
  });
  it("does not say 'the product a product' when the entry has no name", () => {
    expect(describeAudit(made("product.created", {}))).toBe("Created a product");
    expect(describeAudit(made("product.updated", {}))).toBe("Changed a product");
    expect(describeAudit(made("product.deleted", {}))).toBe("Moved a product to the trash");
    expect(describeAudit(made("product.restored", {}))).toBe("Restored a product");
    expect(describeAudit(made("collection.created", {}))).toBe("Created a collection");
    expect(describeAudit(made("subbrand.deleted", {}))).toBe("Deleted a sub brand");
  });
  it("names products and collections, and is in the filter list", () => {
    expect(describeAudit(made("product.created", { name: "Classic felt hat" }))).toBe("Created the product Classic felt hat");
    expect(describeAudit(made("collection.products_updated", { name: "Hats" }))).toBe("Changed the products in Hats");
    expect(describeAudit(made("collection.reordered", {}))).toBe("Changed the order of the collections");
    expect(ACTION_OPTIONS.map((o) => o.value)).toEqual(expect.arrayContaining(["price.set", "stock.adjusted", "collection.reordered", "subbrand.deleted"]));
  });
});

describe("Amazon sentences", () => {
  it("reads an Amazon check and an Amazon SKU change", () => {
    const check = { id: "1", created_at: "2026-11-12T10:15:00Z", actor_label: "Simran Dhindsa", action: "amazon.checked", entity: "amazon_check", entity_id: "c", before: null, after: { source: "report", status: "done", products: 6, differing: 2 }, ip: null };
    expect(describeAudit(check)).toContain("Compared the store with Amazon from an uploaded report: 2 of 6 products need a look");
    const sku = { ...check, action: "variant.amazon_sku_set", entity: "variant", after: { name: "Classic Leather Belt", sku: "CLB-32", amazon_sku: "AMZ-32" } };
    expect(describeAudit(sku)).toContain("Set the Amazon SKU of Classic Leather Belt (CLB-32) to AMZ-32");
    expect(ACTION_OPTIONS.map((o) => o.value)).toEqual(expect.arrayContaining(["amazon.checked", "variant.amazon_sku_set"]));
  });
});

describe("People sentences", () => {
  const row = { id: "1", created_at: "2026-11-15T10:15:00Z", actor_label: "Simran Dhindsa", action: "", entity: "people", entity_id: "x", before: null, after: null, ip: null };
  it("reads a removal, a download and a told list without any number or email", () => {
    expect(describeAudit({ ...row, action: "people.removed", after: { lists: 2, list_names: ["Ranch Hat", "Belts"] } })).toContain("Removed a person who was on 2 lists (Ranch Hat, Belts)");
    expect(describeAudit({ ...row, action: "people.list_exported", after: { list: "Ranch Hat", people: 1 } })).toContain("Downloaded the Ranch Hat list, 1 person");
    expect(describeAudit({ ...row, action: "people.list_told", after: { list: "Ranch Hat", people: 12 } })).toContain("Marked the Ranch Hat list as told, 12 people");
    expect(describeAudit({ ...row, action: "people.merged", after: { lists_moved: 1, lists_joined: 1, choices: 1, phone_moved: true } })).toContain(
      "Merged a record without an account into an account, with 2 lists and 1 choice and the number",
    );
    expect(ACTION_OPTIONS.map((o) => o.value)).toEqual(expect.arrayContaining(["people.removed", "people.merged", "people.list_exported", "people.list_told"]));
  });

  it("reads a leads download with its count", () => {
    expect(describeAudit({ ...row, action: "leads.exported", entity: "lead", after: { leads: 1 } })).toBe("Downloaded 1 lead");
    expect(describeAudit({ ...row, action: "leads.exported", entity: "lead", after: { leads: 40 } })).toBe("Downloaded 40 leads");
    expect(ACTION_OPTIONS.map((o) => o.value)).toContain("leads.exported");
    expect(describeAudit({ ...row, action: "account.pins_changed", entity: "staff", after: { pins: ["/orders", "/expenses"] } })).toBe("Pinned 2 pages in their menu");
    expect(describeAudit({ ...row, action: "account.pins_changed", entity: "staff", after: { pins: [] } })).toBe("Unpinned every page in their menu");
    expect(describeAudit({ ...row, action: "expenses.exported", entity: "expense", after: { month: "2026-12", expenses: 3 } })).toBe("Downloaded 3 expenses of December 2026 as a spreadsheet");
    expect(describeAudit({ ...row, action: "expenses.exported", entity: "expense", after: { month: "2026-12", expenses: 1, format: "pdf" } })).toBe("Downloaded 1 expense of December 2026 as a PDF");
  });

  it("reads an opened contact without showing it", () => {
    expect(describeAudit({ ...row, action: "people.revealed", after: { phone: true, email: false } })).toBe("Opened a person's full mobile number and email");
    expect(ACTION_OPTIONS.map((o) => o.value)).toContain("people.revealed");
  });
  it("says which AI model was chosen, or put back", () => {
    expect(describeAudit(entry("ai_model.changed", { job: "Reading bills", model: "qwen/qwen3.8-27b" }, { job: "Reading bills", model: "meta/vision-x", default: false }))).toBe(
      "Chose meta/vision-x for reading bills",
    );
    expect(describeAudit(entry("ai_model.changed", {}, { job: "Writing", model: "openai/gpt-oss-120b", default: true }))).toBe("Put the writing model back to its default");
  });
  it("reads review answers with the piece and the reason", () => {
    const piece = { piece: "The Ranger, NRV-1983", stars: 4 };
    expect(describeAudit(entry("review.approved", piece, { ...piece, state: "shown", photos_shown: false }))).toBe("Approved the review of The Ranger, NRV-1983, without its photos");
    expect(describeAudit(entry("review.hidden", piece, { ...piece, state: "hidden", hide_reason: "personal" }))).toBe("Hid the review of The Ranger, NRV-1983: personal details");
    expect(describeAudit(entry("review.replied", piece, { ...piece, reply: "" }))).toBe("Removed the reply to the review of The Ranger, NRV-1983");
    expect(ACTION_OPTIONS.some((o) => o.value === "review.hidden")).toBe(true);
  });

  it("says which side's rail changed, and older entries stay the trending rail", () => {
    expect(describeAudit(entry("trending.starred", null, { name: "Ranch Hat", side: "women", position: 1 }))).toBe("Starred Ranch Hat for the women's rail");
    expect(describeAudit(entry("trending.unstarred", { name: "Ranch Hat", side: "women" }, null))).toBe("Took Ranch Hat off the women's rail");
    expect(describeAudit(entry("trending.starred", null, { name: "Ranch Hat", position: 1 }))).toBe("Starred Ranch Hat for the trending rail");
    expect(describeAudit(entry("trending.reordered", { side: "women", order: ["a", "b"] }, { side: "women", order: ["b", "a"] }))).toBe("Changed the order of the women's rail");
    expect(describeAudit(entry("trending.rail_saved", { side: "women", enabled: false }, { side: "women", enabled: true, style: "standard" }))).toBe("Saved the women's rail, showing on the women's front page");
  });

  it("says what changed on a look, not only its title", () => {
    const look = { title: "First Light", line: "", side: "both", focus_x: 50, focus_y: 50, visible: true };
    const changed = (o: Record<string, unknown>) => describeAudit(entry("look.updated", look, { ...look, ...o }));
    expect(changed({ side: "women" })).toMatch(/^Put .*First Light.* in the women's Lookbook$/);
    expect(changed({ line: "Before anyone is up." })).toMatch(/^Changed the line under .*First Light/);
    expect(changed({ focus_y: 20 })).toMatch(/^Changed the part of .*First Light.* a phone shows$/);
    expect(changed({ visible: false })).toMatch(/^Hid .*First Light.* on the store$/);
    expect(changed({ title: "Dawn" })).toMatch(/^Changed the title of .*Dawn/);
    expect(describeAudit(entry("look.shots_updated", { title: "First Light", photos: 1 }, { title: "First Light", photos: 3 }))).toMatch(/^Changed the closer photos of .*First Light.*, now 3$/);
    expect(ACTION_OPTIONS).toContainEqual({ value: "look.shots_updated", label: "Look closer photos changed" });
  });
});
