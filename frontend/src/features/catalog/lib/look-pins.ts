import type { LookPin, PinInput } from "../api/looks";

/** The pins of a look as the server wants them: product, then position on the photo, in pin order. */
export function toPinInput(pins: readonly Pick<LookPin, "product_id" | "x" | "y">[]): PinInput[] {
  return pins.map((p) => ({ product_id: p.product_id, x: p.x, y: p.y }));
}

export const clamp01 = (n: number): number => Math.min(1, Math.max(0, n));

/** The server keeps four decimals, so the page does too and a saved pin never jumps. */
export const round4 = (n: number): number => Math.round(clamp01(n) * 10000) / 10000;

type Box = { left: number; top: number; width: number; height: number };

/** A pointer position as a place on the photo, 0 to 1 across and down. A photo with no size gives the middle. */
export function pointOnPhoto(box: Box, clientX: number, clientY: number): { x: number; y: number } {
  if (box.width <= 0 || box.height <= 0) return { x: 0.5, y: 0.5 };
  return { x: round4((clientX - box.left) / box.width), y: round4((clientY - box.top) / box.height) };
}

/** How far an arrow key moves a pin: a fine step, or a bigger one with Shift. */
export const NUDGE = 0.01;
export const NUDGE_BIG = 0.05;

/** The new place of a pin after an arrow key, or null for any other key. The pin stays on the photo. */
export function nudge(pin: { x: number; y: number }, key: string, big = false): { x: number; y: number } | null {
  const step = big ? NUDGE_BIG : NUDGE;
  switch (key) {
    case "ArrowLeft":
      return { x: round4(pin.x - step), y: pin.y };
    case "ArrowRight":
      return { x: round4(pin.x + step), y: pin.y };
    case "ArrowUp":
      return { x: pin.x, y: round4(pin.y - step) };
    case "ArrowDown":
      return { x: pin.x, y: round4(pin.y + step) };
    default:
      return null;
  }
}

/** Which side of the pin its card opens on, so the card stays on the photo. */
export function cardSide(x: number): "left" | "right" {
  return x > 0.55 ? "left" : "right";
}

/** Whether the card opens above or below the pin. */
export function cardAbove(y: number): boolean {
  return y > 0.6;
}

export function movePin<T extends { product_id: string }>(pins: readonly T[], productId: string, to: { x: number; y: number }): T[] {
  return pins.map((p) => (p.product_id === productId ? { ...p, ...to } : p));
}

export function removePin<T extends { product_id: string }>(pins: readonly T[], productId: string): T[] {
  return pins.filter((p) => p.product_id !== productId);
}
