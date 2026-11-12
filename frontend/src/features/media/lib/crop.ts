import type { CropRect } from "../api/schemas";

export type RatioId = "1x1" | "4x5" | "16x9";

export const RATIOS: { id: RatioId; label: string; ratio: number }[] = [
  { id: "1x1", label: "Square", ratio: 1 },
  { id: "4x5", label: "Portrait 4:5", ratio: 4 / 5 },
  { id: "16x9", label: "Wide 16:9", ratio: 16 / 9 },
];

export type Corner = "nw" | "ne" | "sw" | "se";
export type Point = { x: number; y: number };
export type Size = { w: number; h: number };

/** The smallest frame is this share of the image width, so it is never lost. */
export const MIN_SHARE = 0.1;
export const NUDGE = 0.01;
export const NUDGE_BIG = 0.05;
const EPS = 1e-9;

/** Rectangles are 0 to 1 of the image. Width over height in real pixels equals the ratio. */
function heightFor(w: number, ratio: number, img: Size): number {
  return (w * img.w) / ratio / img.h;
}

/** The biggest frame of this shape that fits the image, in its middle. */
export function centredCrop(img: Size, ratio: number): CropRect {
  let w = 1;
  let h = heightFor(1, ratio, img);
  if (h > 1) {
    h = 1;
    w = (ratio * img.h) / img.w;
  }
  return { x: (1 - w) / 2, y: (1 - h) / 2, w, h };
}

/** The widest a frame of this shape can be inside the image. */
function maxWidth(img: Size, ratio: number): number {
  return centredCrop(img, ratio).w;
}

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

/** Forces a rectangle inside the image with the exact ratio, keeping its middle as close as it can. */
export function fitCrop(rect: CropRect, img: Size, ratio: number): CropRect {
  const top = maxWidth(img, ratio);
  const lo = Math.min(top, MIN_SHARE);
  const w = clamp(rect.w, lo, top);
  const h = heightFor(w, ratio, img);
  const cx = rect.x + rect.w / 2;
  const cy = rect.y + rect.h / 2;
  return { x: clamp(cx - w / 2, 0, 1 - w), y: clamp(cy - h / 2, 0, 1 - h), w, h };
}

/** Moves the frame by a share of the image. It stops at the edges and keeps its size. */
export function moveCrop(rect: CropRect, dx: number, dy: number): CropRect {
  return { ...rect, x: clamp(rect.x + dx, 0, 1 - rect.w), y: clamp(rect.y + dy, 0, 1 - rect.h) };
}

const KEY_DIR: Record<string, Point> = {
  ArrowLeft: { x: -1, y: 0 },
  ArrowRight: { x: 1, y: 0 },
  ArrowUp: { x: 0, y: -1 },
  ArrowDown: { x: 0, y: 1 },
};

/** An arrow key moves the frame 1 percent of the image, 5 percent with Shift. Other keys do nothing. */
export function nudgeCrop(rect: CropRect, key: string, shift: boolean): CropRect | null {
  const dir = KEY_DIR[key];
  if (!dir) return null;
  const step = shift ? NUDGE_BIG : NUDGE;
  return moveCrop(rect, dir.x * step, dir.y * step);
}

/** Makes the frame bigger or smaller around its middle. factor above 1 grows it. */
export function scaleCrop(rect: CropRect, factor: number, img: Size, ratio: number): CropRect {
  return fitCrop({ ...rect, w: rect.w * factor, h: rect.h * factor }, img, ratio);
}

const ANCHOR: Record<Corner, Point> = { nw: { x: 1, y: 1 }, ne: { x: 0, y: 1 }, sw: { x: 1, y: 0 }, se: { x: 0, y: 0 } };

/** Drags one corner to the pointer while the opposite corner stays put. The ratio stays locked. */
export function resizeFromCorner(rect: CropRect, corner: Corner, pointer: Point, img: Size, ratio: number): CropRect {
  const a = ANCHOR[corner];
  const ax = rect.x + rect.w * a.x;
  const ay = rect.y + rect.h * a.y;
  const growsLeft = a.x === 1;
  const growsUp = a.y === 1;
  // Room between the fixed corner and the image edge in the direction of travel.
  const roomW = growsLeft ? ax : 1 - ax;
  const roomH = growsUp ? ay : 1 - ay;
  const top = Math.min(roomW, (roomH * img.h * ratio) / img.w);
  const lo = Math.min(top, MIN_SHARE);
  const wantW = Math.abs(pointer.x - ax);
  const wantH = Math.abs(pointer.y - ay);
  // Take the larger pull so both directions feel followed.
  const w = clamp(Math.max(wantW, (wantH * img.h * ratio) / img.w), lo, top);
  const h = heightFor(w, ratio, img);
  return { x: growsLeft ? ax - w : ax, y: growsUp ? ay - h : ay, w, h };
}

/** True when the rectangle is inside the image and has the ratio, to the tolerance the server uses (1 percent). */
export function cropIsValid(rect: CropRect, img: Size, ratio: number): boolean {
  if (rect.w <= 0 || rect.h <= 0) return false;
  if (rect.x < -EPS || rect.y < -EPS || rect.x + rect.w > 1 + EPS || rect.y + rect.h > 1 + EPS) return false;
  const actual = (rect.w * img.w) / (rect.h * img.h);
  return Math.abs(actual - ratio) / ratio <= 0.01;
}

export function sameCrop(a: CropRect, b: CropRect): boolean {
  return ["x", "y", "w", "h"].every((k) => Math.abs(a[k as keyof CropRect] - b[k as keyof CropRect]) < 1e-4);
}

/** Rounded for sending, and nudged back inside the image if rounding pushed it over. */
export function cropForApi(rect: CropRect): CropRect {
  const r = (v: number) => Math.round(v * 1e6) / 1e6;
  const w = r(rect.w);
  const h = r(rect.h);
  return { x: clamp(r(rect.x), 0, 1 - w), y: clamp(r(rect.y), 0, 1 - h), w, h };
}

/** What the person sees for a ratio: the saved frame when there is one, otherwise the middle. */
export function startingCrop(saved: CropRect | undefined, img: Size, ratio: number): CropRect {
  return saved && cropIsValid(saved, img, ratio) ? saved : centredCrop(img, ratio);
}

/** The pointer position as a share of the image box. */
export function toShare(clientX: number, clientY: number, box: { left: number; top: number; width: number; height: number }): Point {
  return { x: clamp((clientX - box.left) / box.width, 0, 1), y: clamp((clientY - box.top) / box.height, 0, 1) };
}
