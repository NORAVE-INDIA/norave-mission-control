import { describe, expect, it } from "vitest";

import { usedMemory } from "./mac";

describe("usedMemory", () => {
  it("counts app, wired and compressed pages like Activity Monitor", () => {
    const vm = [
      "Mach Virtual Memory Statistics: (page size of 16384 bytes)",
      "Pages free:                                     8257.",
      "Pages active:                                    999.",
      "Pages purgeable:                                  10.",
      "Anonymous pages:                                 110.",
      "Pages wired down:                                 20.",
      "Pages occupied by compressor:                      5.",
    ].join("\n");
    expect(usedMemory(vm)).toBe((100 + 20 + 5) * 16384);
  });
  it("is zero when the Mac reports nothing", () => {
    expect(usedMemory("")).toBe(0);
  });
});
