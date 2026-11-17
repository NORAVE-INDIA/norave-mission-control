import { describe, expect, it } from "vitest";

import { isoFromParts, partsFromIso, todayLocal } from "./datetime-parts";

describe("datetime parts", () => {
  it("round trips through local time", () => {
    const iso = new Date(2026, 10, 12, 15, 5).toISOString();
    const p = partsFromIso(iso);
    expect(p).toEqual({ date: "2026-11-12", hour: 3, minute: 5, meridiem: "PM" });
    expect(isoFromParts(p)).toBe(iso);
  });
  it("reads midnight as 12 AM and noon as 12 PM", () => {
    expect(partsFromIso(new Date(2026, 0, 5, 0, 0).toISOString())).toMatchObject({ hour: 12, meridiem: "AM" });
    expect(partsFromIso(new Date(2026, 0, 5, 12, 30).toISOString())).toMatchObject({ hour: 12, meridiem: "PM" });
    expect(isoFromParts({ date: "2026-01-05", hour: 12, minute: 0, meridiem: "AM" })).toBe(new Date(2026, 0, 5, 0, 0).toISOString());
  });
  it("gives nothing without a date, and the default for bad text", () => {
    expect(isoFromParts({ date: "", hour: 9, minute: 0, meridiem: "AM" })).toBe("");
    expect(partsFromIso("nope").date).toBe("");
  });
  it("names today", () => {
    expect(todayLocal(new Date(2026, 10, 2))).toBe("2026-11-02");
  });
});
