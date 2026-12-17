import { describe, expect, it } from "vitest";

import { liveCountLine } from "./live-count";

describe("liveCountLine", () => {
  it("says how many products and how many are live", () => {
    expect(liveCountLine(0, 0)).toBe("No products yet");
    expect(liveCountLine(1, 1)).toBe("1 product, live");
    expect(liveCountLine(1, 0)).toBe("1 product, none live yet");
    expect(liveCountLine(6, 6)).toBe("6 products, all live");
    expect(liveCountLine(6, 4)).toBe("6 products, 4 live");
    expect(liveCountLine(3, 0)).toBe("3 products, none live yet");
  });
});
