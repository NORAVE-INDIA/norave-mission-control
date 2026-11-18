import { describe, expect, it } from "vitest";

import type { Payments } from "../api/schemas";
import { engineOptions, switchNotes } from "./payments";

const owner = { canSwitch: true, canLive: true };
const admin = { canSwitch: true, canLive: false };
const p = (over: Partial<Payments>): Payments => ({ engine: "simulator", key_mode: "", secret_saved: false, ...over });
const open = (o: ReturnType<typeof engineOptions>) => o.filter((x) => !x.disabled).map((x) => x.value);

describe("payments switch", () => {
  it("without keys only the test checkout is open, and says why", () => {
    expect(open(engineOptions(p({}), owner))).toEqual(["simulator"]);
    expect(switchNotes(p({}), owner)).toEqual(["Save the Razorpay key ID and key secret above to use Razorpay."]);
  });
  it("a key ID without its secret is not enough", () => {
    expect(open(engineOptions(p({ key_mode: "test" }), owner))).toEqual(["simulator"]);
  });
  it("test keys open Razorpay test but not real payments", () => {
    const t = p({ key_mode: "test", secret_saved: true });
    expect(open(engineOptions(t, owner))).toEqual(["simulator", "razorpay_test"]);
    expect(switchNotes(t, owner)[0]).toContain("need live keys");
  });
  it("live keys open real payments for the owner only", () => {
    const l = p({ key_mode: "live", secret_saved: true });
    expect(open(engineOptions(l, owner))).toEqual(["simulator", "razorpay_live"]);
    expect(open(engineOptions(l, admin))).toEqual(["simulator"]);
    expect(switchNotes(l, admin)).toContain("Only the owner turns on real payments.");
  });
  it("an admin cannot leave real payments", () => {
    const on = p({ engine: "razorpay_live", key_mode: "live", secret_saved: true });
    expect(open(engineOptions(on, admin))).toEqual([]);
    expect(switchNotes(on, admin)).toEqual(["Real payments are on. Only the owner turns them off."]);
  });
  it("someone without the switch permission sees it closed with the reason", () => {
    const none = { canSwitch: false, canLive: false };
    expect(open(engineOptions(p({ key_mode: "test", secret_saved: true }), none))).toEqual([]);
    expect(switchNotes(p({}), none)).toEqual(["Only owners and admins switch payments."]);
  });
});
