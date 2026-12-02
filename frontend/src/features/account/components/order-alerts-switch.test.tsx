import { describe, expect, it } from "vitest";

import { alertsLine } from "./order-alerts-switch";

describe("alertsLine", () => {
  it("says the amount comes only for money roles", () => {
    expect(alertsLine({ on: true, default: true, money: true })).toContain("with what was paid");
    expect(alertsLine({ on: true, default: true, money: false })).toContain("only owners, admins and finance see money");
  });
  it("says how to switch on when off", () => {
    expect(alertsLine({ on: false, default: false, money: false })).toMatch(/^Off\./);
  });
  it("never uses an em dash", () => {
    for (const on of [true, false]) for (const money of [true, false]) expect(alertsLine({ on, default: on, money })).not.toMatch(/—|--/);
  });
});
