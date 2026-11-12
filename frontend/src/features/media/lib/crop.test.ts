import { describe, expect, it } from "vitest";

import {
  MIN_SHARE,
  NUDGE,
  NUDGE_BIG,
  RATIOS,
  centredCrop,
  cropForApi,
  cropIsValid,
  fitCrop,
  moveCrop,
  nudgeCrop,
  resizeFromCorner,
  sameCrop,
  scaleCrop,
  startingCrop,
  toShare,
} from "./crop";

const SHAPES = [
  { name: "landscape", w: 4000, h: 3000 },
  { name: "portrait", w: 3000, h: 4000 },
  { name: "square", w: 1000, h: 1000 },
  { name: "panorama", w: 6000, h: 1500 },
];

describe("centredCrop", () => {
  it.each(SHAPES.flatMap((s) => RATIOS.map((r) => [s, r] as const)))("fits %j with ratio %j, centred, inside the image", (img, r) => {
    const c = centredCrop(img, r.ratio);
    expect(cropIsValid(c, img, r.ratio)).toBe(true);
    expect(c.x + c.w / 2).toBeCloseTo(0.5, 9);
    expect(c.y + c.h / 2).toBeCloseTo(0.5, 9);
    // The biggest that fits: it touches the image on at least one axis.
    expect(Math.max(c.w, c.h)).toBeCloseTo(1, 9);
  });

  it("cuts a 4:3 landscape into a square by trimming the sides", () => {
    const c = centredCrop({ w: 4000, h: 3000 }, 1);
    expect(c.h).toBe(1);
    expect(c.w).toBeCloseTo(0.75, 9);
    expect(c.x).toBeCloseTo(0.125, 9);
  });
});

describe("fitCrop", () => {
  const img = { w: 4000, h: 3000 };
  it("locks the ratio in real pixels", () => {
    const c = fitCrop({ x: 0.1, y: 0.1, w: 0.4, h: 0.9 }, img, 16 / 9);
    expect(cropIsValid(c, img, 16 / 9)).toBe(true);
  });
  it("clamps a frame that sticks out back inside", () => {
    const c = fitCrop({ x: 0.9, y: 0.9, w: 0.5, h: 0.5 }, img, 1);
    expect(c.x).toBeGreaterThanOrEqual(0);
    expect(c.y).toBeGreaterThanOrEqual(0);
    expect(c.x + c.w).toBeLessThanOrEqual(1 + 1e-9);
    expect(c.y + c.h).toBeLessThanOrEqual(1 + 1e-9);
  });
  it("never lets the frame get tiny or bigger than the image allows", () => {
    expect(fitCrop({ x: 0.5, y: 0.5, w: 0.001, h: 0.001 }, img, 1).w).toBeCloseTo(MIN_SHARE, 9);
    expect(fitCrop({ x: 0, y: 0, w: 5, h: 5 }, img, 1).w).toBeCloseTo(0.75, 9);
  });
});

describe("moveCrop", () => {
  const rect = { x: 0.2, y: 0.2, w: 0.5, h: 0.5 };
  it("moves by the amount and keeps its size", () => {
    const m = moveCrop(rect, 0.1, -0.05);
    expect(m).toEqual({ x: 0.30000000000000004, y: 0.15000000000000002, w: 0.5, h: 0.5 });
  });
  it("stops at every edge", () => {
    expect(moveCrop(rect, -1, -1)).toMatchObject({ x: 0, y: 0 });
    expect(moveCrop(rect, 1, 1)).toMatchObject({ x: 0.5, y: 0.5 });
  });
});

describe("nudgeCrop", () => {
  const rect = { x: 0.3, y: 0.3, w: 0.4, h: 0.4 };
  it("moves 1 percent per arrow key", () => {
    expect(nudgeCrop(rect, "ArrowRight", false)?.x).toBeCloseTo(0.3 + NUDGE, 9);
    expect(nudgeCrop(rect, "ArrowLeft", false)?.x).toBeCloseTo(0.3 - NUDGE, 9);
    expect(nudgeCrop(rect, "ArrowDown", false)?.y).toBeCloseTo(0.3 + NUDGE, 9);
    expect(nudgeCrop(rect, "ArrowUp", false)?.y).toBeCloseTo(0.3 - NUDGE, 9);
  });
  it("moves 5 percent with Shift", () => {
    expect(nudgeCrop(rect, "ArrowRight", true)?.x).toBeCloseTo(0.3 + NUDGE_BIG, 9);
  });
  it("stays inside the image at the edge", () => {
    const edge = { x: 0, y: 0, w: 0.4, h: 0.4 };
    expect(nudgeCrop(edge, "ArrowLeft", true)).toMatchObject({ x: 0, y: 0 });
  });
  it("ignores other keys", () => {
    expect(nudgeCrop(rect, "a", false)).toBeNull();
    expect(nudgeCrop(rect, "Enter", false)).toBeNull();
  });
});

describe("scaleCrop", () => {
  const img = { w: 4000, h: 3000 };
  it("grows and shrinks around the middle with the ratio kept", () => {
    const start = { x: 0.25, y: 0.25, w: 0.4, h: 0.4 };
    const fitted = fitCrop(start, img, 1);
    const big = scaleCrop(fitted, 1.2, img, 1);
    const small = scaleCrop(fitted, 0.8, img, 1);
    expect(big.w).toBeGreaterThan(fitted.w);
    expect(small.w).toBeLessThan(fitted.w);
    for (const c of [big, small]) expect(cropIsValid(c, img, 1)).toBe(true);
  });
});

describe("resizeFromCorner", () => {
  const img = { w: 4000, h: 3000 };
  const ratio = 4 / 5;
  const start = fitCrop({ x: 0.3, y: 0.2, w: 0.3, h: 0.5 }, img, ratio);

  it.each(["nw", "ne", "sw", "se"] as const)("keeps the ratio and the image bounds when dragging %s anywhere", (corner) => {
    for (const p of [
      { x: 0, y: 0 },
      { x: 1, y: 1 },
      { x: 0.5, y: 0.5 },
      { x: 0.9, y: 0.1 },
      { x: 0.1, y: 0.95 },
    ]) {
      const r = resizeFromCorner(start, corner, p, img, ratio);
      expect(cropIsValid(r, img, ratio)).toBe(true);
      expect(r.w).toBeGreaterThanOrEqual(MIN_SHARE - 1e-9);
    }
  });

  it("keeps the opposite corner fixed", () => {
    const r = resizeFromCorner(start, "se", { x: 0.7, y: 0.9 }, img, ratio);
    expect(r.x).toBeCloseTo(start.x, 9);
    expect(r.y).toBeCloseTo(start.y, 9);
    const nw = resizeFromCorner(start, "nw", { x: 0.05, y: 0.05 }, img, ratio);
    expect(nw.x + nw.w).toBeCloseTo(start.x + start.w, 9);
    expect(nw.y + nw.h).toBeCloseTo(start.y + start.h, 9);
  });

  it("grows when the pointer moves out and shrinks when it moves in", () => {
    const out = resizeFromCorner(start, "se", { x: 0.8, y: 0.95 }, img, ratio);
    const inward = resizeFromCorner(start, "se", { x: 0.4, y: 0.4 }, img, ratio);
    expect(out.w).toBeGreaterThan(start.w);
    expect(inward.w).toBeLessThan(start.w);
  });
});

describe("validity and saving", () => {
  const img = { w: 4000, h: 3000 };
  it("accepts a ratio within 1 percent and refuses one beyond it", () => {
    const c = centredCrop(img, 1);
    expect(cropIsValid(c, img, 1)).toBe(true);
    expect(cropIsValid({ ...c, w: c.w * 1.005 > 1 ? c.w : c.w * 1.005 }, img, 1)).toBe(true);
    expect(cropIsValid({ ...c, w: c.w * 0.9 }, img, 1)).toBe(false);
    expect(cropIsValid({ x: 0.5, y: 0, w: 0.75, h: 1 }, img, 1)).toBe(false);
  });
  it("rounds for the API without leaving the image", () => {
    const r = cropForApi({ x: 0.1234567891, y: 0.2, w: 0.5, h: 0.5 });
    expect(r.x).toBe(0.123457);
    const edge = cropForApi({ x: 0.5000004, y: 0, w: 0.4999999, h: 1 });
    expect(edge.x + edge.w).toBeLessThanOrEqual(1);
  });
  it("tells whether two crops are the same", () => {
    expect(sameCrop({ x: 0.1, y: 0.1, w: 0.5, h: 0.5 }, { x: 0.10001, y: 0.1, w: 0.5, h: 0.5 })).toBe(true);
    expect(sameCrop({ x: 0.1, y: 0.1, w: 0.5, h: 0.5 }, { x: 0.2, y: 0.1, w: 0.5, h: 0.5 })).toBe(false);
  });
  it("starts from the saved crop when it is usable, else the middle", () => {
    const saved = fitCrop({ x: 0.1, y: 0, w: 0.5, h: 0.5 }, img, 1);
    expect(startingCrop(saved, img, 1)).toEqual(saved);
    expect(startingCrop(undefined, img, 1)).toEqual(centredCrop(img, 1));
    expect(startingCrop({ x: 0, y: 0, w: 1, h: 1 }, img, 1)).toEqual(centredCrop(img, 1));
  });
  it("turns pointer positions into shares of the image, clamped", () => {
    const box = { left: 100, top: 50, width: 200, height: 100 };
    expect(toShare(200, 100, box)).toEqual({ x: 0.5, y: 0.5 });
    expect(toShare(0, 1000, box)).toEqual({ x: 0, y: 1 });
  });
});
