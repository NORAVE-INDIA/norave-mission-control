import { describe, expect, it } from "vitest";

import { REPEAT_MS, createReadGate, mirrorFor, nearestValid } from "./read-gate";

const GOOD = "4006381333931";
const OTHER = "2000000000015";

describe("read gate", () => {
  it("counts a code only after two frames agree, and once while it stays in view", () => {
    let t = 0;
    const gate = createReadGate(() => t);
    expect(gate.frame([{ raw: GOOD }])).toBe("");
    t += 100;
    expect(gate.frame([{ raw: GOOD }])).toBe(GOOD);
    for (let i = 0; i < 10; i++) {
      t += 100;
      expect(gate.frame([{ raw: GOOD }])).toBe("");
    }
  });

  it("counts the same code again only after it left the picture for a moment", () => {
    let t = 0;
    const gate = createReadGate(() => t);
    gate.frame([{ raw: GOOD }]);
    gate.frame([{ raw: GOOD }]);
    t += 100;
    gate.frame([]);
    t += 100;
    gate.frame([{ raw: GOOD }]);
    expect(gate.frame([{ raw: GOOD }])).toBe("");
    t += REPEAT_MS + 50;
    gate.frame([]);
    gate.frame([{ raw: GOOD }]);
    expect(gate.frame([{ raw: GOOD }])).toBe(GOOD);
  });

  it("never counts a read whose last digit is wrong, and a different code starts over", () => {
    const gate = createReadGate(() => 0);
    expect(gate.frame([{ raw: "4006381333932" }])).toBe("");
    expect(gate.frame([{ raw: "4006381333932" }])).toBe("");
    gate.frame([{ raw: GOOD }]);
    expect(gate.frame([{ raw: OTHER }])).toBe("");
    expect(gate.frame([{ raw: OTHER }])).toBe(OTHER);
  });

  it("takes the code nearest the middle when several are in view, and reads a UPC as its EAN", () => {
    expect(nearestValid([{ raw: OTHER, x: 0.1, y: 0.1 }, { raw: GOOD, x: 0.52, y: 0.48 }])).toBe(GOOD);
    expect(nearestValid([{ raw: "036000291452" }])).toBe("0036000291452");
  });
});

describe("mirror", () => {
  it("flips a camera facing the person or one that does not say, never the back camera, and a saved choice wins", () => {
    expect(mirrorFor("user", null)).toBe(true);
    expect(mirrorFor(undefined, null)).toBe(true);
    expect(mirrorFor("environment", null)).toBe(false);
    expect(mirrorFor("environment", "flip")).toBe(true);
    expect(mirrorFor("user", "plain")).toBe(false);
  });
});
