import { describe, expect, it } from "vitest";

import { addRead, nextSize } from "./scan-sizes";

const SIZES = [
  { id: "s", name: "S" },
  { id: "m", name: "M, Tan" },
  { id: "l", name: "L" },
];

describe("scan sizes in order", () => {
  it("fills the sizes top to bottom, one read each", () => {
    let reads = addRead(SIZES, [], "4006381333931").reads;
    expect(nextSize(SIZES, reads)?.name).toBe("M, Tan");
    reads = addRead(SIZES, reads, "2000000000015").reads;
    expect(reads.map((r) => [r.id, r.code])).toEqual([
      ["s", "4006381333931"],
      ["m", "2000000000015"],
    ]);
  });

  it("refuses the same code for a second size and names the first", () => {
    const reads = addRead(SIZES, [], "4006381333931").reads;
    const out = addRead(SIZES, reads, "4006381333931");
    expect(out.filled).toBe(false);
    expect(out.reads).toHaveLength(1);
    expect(out.said).toContain("S");
  });

  it("changes nothing once every size has a read, and Undo is just dropping the last", () => {
    let reads = addRead(SIZES, [], "1").reads;
    reads = addRead(SIZES, reads, "2").reads;
    reads = addRead(SIZES, reads, "3").reads;
    expect(nextSize(SIZES, reads)).toBeNull();
    expect(addRead(SIZES, reads, "4").filled).toBe(false);
    expect(nextSize(SIZES, reads.slice(0, -1))?.id).toBe("l");
  });
});
