import { renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { useRequestKey } from "./request-key";

describe("useRequestKey", () => {
  it("keeps the key for the same body and makes a new one when the body changes", () => {
    const { result } = renderHook(() => useRequestKey());
    const a = result.current({ price: 100 });
    expect(result.current({ price: 100 })).toBe(a);
    const b = result.current({ price: 200 });
    expect(b).not.toBe(a);
    expect(result.current({ price: 200 })).toBe(b);
  });
});
