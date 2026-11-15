import { describe, expect, it } from "vitest";

import { cardAbove, cardSide, clamp01, movePin, nudge, pointOnPhoto, removePin, round4, toPinInput } from "./look-pins";

describe("pointOnPhoto", () => {
  const box = { left: 100, top: 50, width: 400, height: 600 };
  it("turns a click into a place on the photo", () => {
    expect(pointOnPhoto(box, 300, 350)).toEqual({ x: 0.5, y: 0.5 });
    expect(pointOnPhoto(box, 100, 50)).toEqual({ x: 0, y: 0 });
    expect(pointOnPhoto(box, 500, 650)).toEqual({ x: 1, y: 1 });
  });
  it("keeps a pointer that left the photo on its edge", () => {
    expect(pointOnPhoto(box, 20, 9999)).toEqual({ x: 0, y: 1 });
  });
  it("rounds to four decimals", () => {
    expect(pointOnPhoto(box, 100 + 400 / 3, 50)).toEqual({ x: 0.3333, y: 0 });
  });
  it("gives the middle for a photo with no size", () => {
    expect(pointOnPhoto({ left: 0, top: 0, width: 0, height: 0 }, 5, 5)).toEqual({ x: 0.5, y: 0.5 });
  });
});

describe("nudge", () => {
  it("moves one step per arrow key", () => {
    expect(nudge({ x: 0.5, y: 0.5 }, "ArrowLeft")).toEqual({ x: 0.49, y: 0.5 });
    expect(nudge({ x: 0.5, y: 0.5 }, "ArrowRight")).toEqual({ x: 0.51, y: 0.5 });
    expect(nudge({ x: 0.5, y: 0.5 }, "ArrowUp")).toEqual({ x: 0.5, y: 0.49 });
    expect(nudge({ x: 0.5, y: 0.5 }, "ArrowDown")).toEqual({ x: 0.5, y: 0.51 });
  });
  it("moves further with Shift", () => {
    expect(nudge({ x: 0.5, y: 0.5 }, "ArrowRight", true)).toEqual({ x: 0.55, y: 0.5 });
  });
  it("never leaves the photo", () => {
    expect(nudge({ x: 0, y: 0 }, "ArrowLeft")).toEqual({ x: 0, y: 0 });
    expect(nudge({ x: 1, y: 1 }, "ArrowDown", true)).toEqual({ x: 1, y: 1 });
  });
  it("ignores other keys", () => {
    expect(nudge({ x: 0.5, y: 0.5 }, "a")).toBeNull();
  });
});

describe("pin helpers", () => {
  const pins = [
    { product_id: "a", x: 0.1, y: 0.2 },
    { product_id: "b", x: 0.8, y: 0.9 },
  ];
  it("moves only the pin asked", () => {
    expect(movePin(pins, "b", { x: 0.7, y: 0.6 })).toEqual([pins[0], { product_id: "b", x: 0.7, y: 0.6 }]);
  });
  it("removes a pin and keeps the order", () => {
    expect(removePin(pins, "a")).toEqual([pins[1]]);
  });
  it("sends only what the server reads", () => {
    expect(toPinInput([{ ...pins[0], product_id: "a" }])).toEqual([{ product_id: "a", x: 0.1, y: 0.2 }]);
  });
  it("opens the card toward the middle of the photo", () => {
    expect(cardSide(0.2)).toBe("right");
    expect(cardSide(0.85)).toBe("left");
    expect(cardAbove(0.9)).toBe(true);
    expect(cardAbove(0.2)).toBe(false);
  });
  it("clamps and rounds", () => {
    expect(clamp01(-3)).toBe(0);
    expect(clamp01(7)).toBe(1);
    expect(round4(0.123456)).toBe(0.1235);
  });
});
