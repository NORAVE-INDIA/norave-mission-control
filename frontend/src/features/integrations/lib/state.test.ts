import { describe, expect, it } from "vitest";

import type { Integration } from "../api/schemas";
import { integrationState, isDirty, missingFields, saveBody, stateLabel, stepLabel, storeUsesLine } from "./state";

const turnstile = (over: Partial<Integration> = {}): Integration => ({
  key: "turnstile",
  name: "Cloudflare Turnstile",
  description: "Checks sign ins come from people.",
  status: "live",
  fields: [
    { key: "site_key", label: "Site key", secret: false, set: true, value: "0x4AAA" },
    { key: "secret_key", label: "Secret key", secret: true, set: true, hint: "abcd" },
  ],
  last_tested_at: null,
  last_test_ok: null,
  ...over,
});

describe("integrationState", () => {
  it("is not set up while any setting is missing", () => {
    const i = turnstile({ fields: [{ key: "site_key", label: "Site key", secret: false, set: false }, { key: "secret_key", label: "Secret key", secret: true, set: true, hint: "abcd" }] });
    expect(integrationState(i)).toBe("not_set_up");
  });
  it("is saved but not tested until a test has run", () => {
    expect(integrationState(turnstile())).toBe("untested");
  });
  it("is connected after a passing test and failed after a failing one", () => {
    expect(integrationState(turnstile({ last_tested_at: "2026-11-12T10:00:00Z", last_test_ok: true }))).toBe("connected");
    expect(integrationState(turnstile({ last_tested_at: "2026-11-12T10:00:00Z", last_test_ok: false }))).toBe("test_failed");
  });
  it("is coming later for integrations that are not live, whatever their settings", () => {
    expect(integrationState(turnstile({ status: "later" }))).toBe("later");
  });
});

describe("labels", () => {
  it("names the step, however the server writes it", () => {
    for (const s of ["S17", "s17", 17, "Step 17"]) expect(stepLabel(s)).toBe("S17");
    expect(stateLabel("later", "S10a")).toBe("Coming in step S10a");
    expect(stateLabel("later", null)).toBe("Coming later");
    expect(stateLabel("connected", null)).toBe("Connected");
    expect(stateLabel("not_set_up", null)).toBe("Not set up");
    expect(stateLabel("test_failed", null)).toBe("Test failed");
  });
  it("has no em dashes or double dashes", () => {
    for (const s of ["connected", "not_set_up", "test_failed", "untested", "later"] as const) expect(stateLabel(s, "S8")).not.toMatch(/—|--/);
  });
  it("writes what the store does with it", () => {
    expect(storeUsesLine(true)).toMatch(/store/);
    expect(storeUsesLine(false)).toBeNull();
    expect(storeUsesLine(null)).toBeNull();
  });
});

describe("saving", () => {
  const typed = (pub: Record<string, string>, secret: Record<string, string> = {}) => ({ public: pub, secret });
  it("sends an empty string for a secret nobody retyped, so the saved one stays", () => {
    expect(saveBody(turnstile(), typed({ site_key: " 0x4BBB " }))).toEqual({ site_key: "0x4BBB", secret_key: "" });
    expect(saveBody(turnstile(), typed({ site_key: "0x4AAA" }, { secret_key: "new" }))).toEqual({ site_key: "0x4AAA", secret_key: "new" });
  });
  it("is dirty only when a public setting differs or a secret was typed", () => {
    expect(isDirty(turnstile(), typed({ site_key: "0x4AAA" }))).toBe(false);
    expect(isDirty(turnstile(), typed({ site_key: "0x4BBB" }))).toBe(true);
    expect(isDirty(turnstile(), typed({ site_key: "0x4AAA" }, { secret_key: "x" }))).toBe(true);
  });
  it("asks for settings that were never saved", () => {
    const i = turnstile({ fields: [{ key: "site_key", label: "Site key", secret: false, set: false }, { key: "secret_key", label: "Secret key", secret: true, set: false }] });
    expect(missingFields(i, typed({ site_key: "" }))).toEqual({ site_key: "Enter the site key.", secret_key: "Enter the secret key." });
    expect(missingFields(i, typed({ site_key: "a" }, { secret_key: "b" }))).toEqual({});
    expect(missingFields(turnstile(), typed({ site_key: "0x4AAA" }))).toEqual({});
  });
  it("never asks for an optional setting, and counts the integration set up without it", () => {
    const i = turnstile({
      fields: [
        { key: "site_key", label: "Site key", secret: false, set: true, value: "0x4AAA" },
        { key: "webhook_token", label: "Webhook token", secret: true, set: false, optional: true },
      ],
    });
    expect(missingFields(i, typed({ site_key: "0x4AAA" }))).toEqual({});
    expect(integrationState(i)).toBe("untested");
  });
});
