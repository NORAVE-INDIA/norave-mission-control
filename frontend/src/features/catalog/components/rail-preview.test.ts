import { describe, expect, it } from "vitest";

import { withShownOrder } from "./rail-preview";

describe("withShownOrder", () => {
  it("moves the pieces on the rail and leaves the hidden ones in their places", () => {
    // b is starred but not on the store, so the rail shows a, c, d.
    expect(withShownOrder(["a", "b", "c", "d"], ["d", "a", "c"])).toEqual(["d", "b", "a", "c"]);
    expect(withShownOrder(["a", "b"], ["b", "a"])).toEqual(["b", "a"]);
  });
});
