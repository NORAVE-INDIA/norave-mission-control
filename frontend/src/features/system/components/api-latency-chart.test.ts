import { describe, expect, it } from "vitest";

import { ms } from "./api-latency-chart";

describe("response time label", () => {
  it("keeps one decimal under 10 ms and rounds above", () => {
    expect(ms(0.84)).toBe("0.8 ms");
    expect(ms(4.25)).toBe("4.3 ms");
    expect(ms(37.6)).toBe("38 ms");
  });
});
