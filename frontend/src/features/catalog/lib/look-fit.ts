/**
 * Placing a cut-out model on the look frame: a tall 2:3 see-through frame the model stands in. The photo is never
 * cropped. The frame grows round it, so nothing of the model is lost. These sums mirror the server's
 * (backend/internal/media/process/lookfit.go), so the frame only offers places the server takes.
 */

/** Width over height of every look. */
export const LOOK_RATIO = 2 / 3;

/** Where the model stands: its height as a share of the frame's height, and its middle across and down. */
export type LookPlace = { height: number; x: number; y: number };

/** The limits the server sends with the photo. */
export type FitRules = { min_height: number; max_height: number; edge_gap: number; side_gap: number; centre_drift: number };

/** The box round the model in the photo's pixels: left, top, right, bottom. */
export type Subject = readonly [number, number, number, number];

const clamp = (v: number, lo: number, hi: number): number => (hi < lo ? (lo + hi) / 2 : Math.max(lo, Math.min(hi, v)));

/** The model's width over its height. */
export function aspectOf(s: Subject): number {
  const h = s[3] - s[1];
  return h > 0 ? (s[2] - s[0]) / h : 1;
}

/** The nearest place inside the rules: never too small or large, never past the edges or too far off the middle. */
export function clampPlace(p: LookPlace, aspect: number, r: FitRules): LookPlace {
  const height = clamp(p.height, r.min_height, r.max_height);
  const half = height / 2;
  const y = clamp(p.y, r.edge_gap + half, 1 - r.edge_gap - half);
  const halfW = (height * aspect) / LOOK_RATIO / 2;
  const x = clamp(p.x, Math.max(0.5 - r.centre_drift, r.side_gap + halfW), Math.min(0.5 + r.centre_drift, 1 - r.side_gap - halfW));
  return { height, x, y };
}

/** How close to the middle a drag snaps onto it, as a share of the frame. */
export const SNAP = 0.008;

/** Snaps the model onto the middle lines when it is dragged close to them. */
export function snapPlace(p: LookPlace): LookPlace {
  return { ...p, x: Math.abs(p.x - 0.5) < SNAP ? 0.5 : p.x, y: Math.abs(p.y - 0.5) < SNAP ? 0.5 : p.y };
}

/** The place after dragging by dx and dy (shares of the frame's width and height) from where the drag began. */
export function movePlace(start: LookPlace, dx: number, dy: number, aspect: number, r: FitRules): LookPlace {
  return clampPlace(snapPlace({ ...start, x: start.x + dx, y: start.y + dy }), aspect, r);
}

/** The place after changing the model's size, kept where it stands as far as the rules allow. */
export function resizePlace(p: LookPlace, height: number, aspect: number, r: FitRules): LookPlace {
  return clampPlace({ ...p, height }, aspect, r);
}

export const MOVE_STEP = 0.005;
export const MOVE_STEP_BIG = 0.02;
export const SIZE_STEP = 0.01;

/** The place after a key: arrows move (Shift for bigger steps), plus and minus change the size. Null for any other key. */
export function keyPlace(p: LookPlace, key: string, big: boolean, aspect: number, r: FitRules): LookPlace | null {
  const step = big ? MOVE_STEP_BIG : MOVE_STEP;
  switch (key) {
    case "ArrowLeft":
      return clampPlace({ ...p, x: p.x - step }, aspect, r);
    case "ArrowRight":
      return clampPlace({ ...p, x: p.x + step }, aspect, r);
    case "ArrowUp":
      return clampPlace({ ...p, y: p.y - step }, aspect, r);
    case "ArrowDown":
      return clampPlace({ ...p, y: p.y + step }, aspect, r);
    case "+":
    case "=":
      return resizePlace(p, p.height + SIZE_STEP, aspect, r);
    case "-":
    case "_":
      return resizePlace(p, p.height - SIZE_STEP, aspect, r);
    default:
      return null;
  }
}

/** Where the photo sits in the frame, as shares of the frame's width and height, for a model at place p. */
export function photoBox(p: LookPlace, s: Subject, width: number, height: number): { left: number; top: number; width: number; height: number } {
  const sh = s[3] - s[1];
  const down = sh > 0 ? p.height / sh : 0; // share of the frame's height per photo pixel
  const across = down / LOOK_RATIO; // share of the frame's width per photo pixel
  return {
    left: p.x - ((s[0] + s[2]) / 2) * across,
    top: p.y - ((s[1] + s[3]) / 2) * down,
    width: width * across,
    height: height * down,
  };
}

/** The place as the server takes it: four decimals. */
export function toServer(p: LookPlace): LookPlace {
  const r = (n: number) => Math.round(n * 10000) / 10000;
  return { height: r(p.height), x: r(p.x), y: r(p.y) };
}

/** The model's size as a person reads it: a whole percent of the frame's height. */
export function sizeLabel(height: number): string {
  return `${Math.round(height * 100)}%`;
}

/** Answers from adding a look that fitting the photo to the look frame can fix. */
export const FITTABLE_CODES: ReadonlySet<string> = new Set(["LOOK_PHOTO_EDGE", "LOOK_PHOTO_SHAPE", "LOOK_PHOTO_SMALL", "LOOK_PHOTO_FRAMING"]);
