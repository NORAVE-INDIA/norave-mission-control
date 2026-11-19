import { describe, expect, it } from "vitest";

import { timelineItems } from "./order-sheet";

const at = "2026-11-19T10:00:00Z";
const ev = (from: string, to: string) => ({ from, to, by: "Simran", note: "", at });

describe("order timeline", () => {
  it("leads with the placing when no event says so", () => {
    expect(timelineItems({ created_at: at, timeline: [] }).map((i) => i.title)).toEqual(["Order placed"]);
    expect(timelineItems({ created_at: at, timeline: [ev("pending_payment", "paid")] }).map((i) => i.title)).toEqual(["Order placed", "Waiting for payment to paid"]);
  });

  it("does not repeat the placing when the first event is it", () => {
    expect(timelineItems({ created_at: at, timeline: [ev("", "pending_payment")] }).map((i) => i.title)).toEqual(["Waiting for payment"]);
  });

  it("marks a cancel in red", () => {
    expect(timelineItems({ created_at: at, timeline: [ev("paid", "cancelled")] })[1].tone).toBe("danger");
  });

  it("titles a tracking correction by its state alone", () => {
    expect(timelineItems({ created_at: at, timeline: [ev("shipped", "shipped")] })[1].title).toBe("On its way");
  });
});
