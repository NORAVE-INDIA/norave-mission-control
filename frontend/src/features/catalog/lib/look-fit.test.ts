import { describe, expect, it } from "vitest";

import { aspectOf, clampPlace, keyPlace, LOOK_RATIO, movePlace, photoBox, resizePlace, sizeLabel, toServer, type FitRules, type Subject } from "./look-fit";

// The rules the server sends, and the turban photo: 941 by 1672, the model from (6, 7) to (940, 1662).
const rules: FitRules = { min_height: 0.82, max_height: 0.98, edge_gap: 0.01, side_gap: 0.025, centre_drift: 0.1 };
const subject: Subject = [6, 7, 940, 1662];
const aspect = aspectOf(subject);
const home = { height: 0.9, x: 0.5, y: 0.5 };

describe("clampPlace", () => {
  it("keeps the house place as it is", () => {
    expect(clampPlace(home, aspect, rules)).toEqual(home);
  });
  it("keeps the model's size inside the limits", () => {
    expect(clampPlace({ ...home, height: 2 }, aspect, rules).height).toBe(0.98);
    expect(clampPlace({ ...home, height: 0.1 }, aspect, rules).height).toBe(0.82);
  });
  it("never lets the head or the feet past the gaps", () => {
    const up = clampPlace({ ...home, y: 0 }, aspect, rules);
    expect(up.y - up.height / 2).toBeCloseTo(0.01, 9);
    const down = clampPlace({ ...home, y: 1 }, aspect, rules);
    expect(down.y + down.height / 2).toBeCloseTo(0.99, 9);
  });
  it("keeps the model near the middle and inside the sides", () => {
    const p = clampPlace({ ...home, x: 0.95 }, aspect, rules);
    const halfW = (p.height * aspect) / LOOK_RATIO / 2;
    expect(p.x).toBeLessThanOrEqual(0.6);
    expect(p.x + halfW).toBeLessThanOrEqual(1 - 0.025 + 1e-9);
  });
});

describe("moving and sizing", () => {
  it("snaps onto the middle when dragged close to it", () => {
    expect(movePlace(home, 0.005, -0.004, aspect, rules)).toEqual(home);
  });
  it("moves freely away from the middle", () => {
    expect(movePlace(home, 0.05, 0, aspect, rules).x).toBeCloseTo(0.55, 9);
  });
  it("shrinking keeps the model where it stands", () => {
    const p = resizePlace({ height: 0.9, x: 0.55, y: 0.5 }, 0.85, aspect, rules);
    expect(p).toEqual({ height: 0.85, x: 0.55, y: 0.5 });
  });
  it("arrow keys move, plus and minus change the size, other keys do nothing", () => {
    expect(keyPlace(home, "ArrowRight", false, aspect, rules)?.x).toBeCloseTo(0.505, 9);
    expect(keyPlace(home, "ArrowLeft", true, aspect, rules)?.x).toBeCloseTo(0.48, 9);
    expect(keyPlace(home, "+", false, aspect, rules)?.height).toBeCloseTo(0.91, 9);
    expect(keyPlace(home, "-", false, aspect, rules)?.height).toBeCloseTo(0.89, 9);
    expect(keyPlace(home, "a", false, aspect, rules)).toBeNull();
  });
});

describe("photoBox", () => {
  it("puts the model's box exactly on the place", () => {
    const b = photoBox(home, subject, 941, 1672);
    const sh = subject[3] - subject[1];
    // The model's top and bottom, as shares of the frame's height.
    const top = b.top + (subject[1] / 1672) * b.height;
    const bottom = b.top + (subject[3] / 1672) * b.height;
    expect(bottom - top).toBeCloseTo(0.9, 9);
    expect((top + bottom) / 2).toBeCloseTo(0.5, 9);
    const middle = b.left + ((subject[0] + subject[2]) / 2 / 941) * b.width;
    expect(middle).toBeCloseTo(0.5, 9);
    expect(b.height).toBeCloseTo((1672 * 0.9) / sh, 9);
  });
});

describe("words and numbers", () => {
  it("sends four decimals and shows a whole percent", () => {
    expect(toServer({ height: 0.912345, x: 0.5, y: 0.499999 })).toEqual({ height: 0.9123, x: 0.5, y: 0.5 });
    expect(sizeLabel(0.904)).toBe("90%");
  });
});
