import { describe, expect, it } from "vitest";

import { plateFor } from "./dashboard-plate";

describe("plateFor", () => {
  it("picks the photograph for each part of the day", () => {
    expect(plateFor(4).src).toContain("winter-night");
    expect(plateFor(5).src).toContain("atelier");
    expect(plateFor(12).src).toContain("kelpie");
    expect(plateFor(17).src).toBe("/brand/home-winter.webp");
    expect(plateFor(21).src).toContain("winter-night");
  });
});
