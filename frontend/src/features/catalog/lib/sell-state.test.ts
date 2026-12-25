import { describe, expect, it } from "vitest";

import { FIELDS, toFormValues, toPatch } from "./product-form";
import { SELL_STATES, sellStateLabel } from "./sell-state";

describe("how a product is sold", () => {
  it("has three choices, each with a plain hint and no dashes", () => {
    expect(SELL_STATES.map((s) => s.label)).toEqual(["Notify me", "Pre-order", "Ready to ship"]);
    for (const s of SELL_STATES) expect(s.description).not.toMatch(/--|—/);
    expect(sellStateLabel("preorder")).toBe("Pre-order");
    expect(sellStateLabel("")).toBe("Notify me");
    expect(SELL_STATES.find((s) => s.value === "ready")?.description).toContain("buy it now");
  });

  it("travels in the form and the save like every other field", () => {
    expect(FIELDS.sell_state.convert).toBe("required");
    const base = toFormValues({ name: "Hat", slug: "hat", sell_state: "notify", made_for: "men" } as never);
    expect(base.sell_state).toBe("notify");
    expect(toPatch({ ...base, sell_state: "ready" }, base)).toEqual({ sell_state: "ready" });
    expect(toPatch(base, base)).toEqual({});
  });
});
