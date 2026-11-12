/** Keeps a focus value a whole number from 0 to 100. */
export function clampPct(n: number): number {
  if (!Number.isFinite(n)) return 50;
  return Math.min(100, Math.max(0, Math.round(n)));
}

/** The CSS object-position of a focus point, for example "50% 60%". */
export function cssPosition(x: number, y: number): string {
  return `${clampPct(x)}% ${clampPct(y)}%`;
}

/** Where a click landed inside a box, as whole percentages. */
export function pointInBox(clientX: number, clientY: number, box: { left: number; top: number; width: number; height: number }): { x: number; y: number } {
  if (box.width <= 0 || box.height <= 0) return { x: 50, y: 50 };
  return { x: clampPct(((clientX - box.left) / box.width) * 100), y: clampPct(((clientY - box.top) / box.height) * 100) };
}

/** One step of a stepper: 5 up or down, kept inside 0 to 100. */
export function step(n: number, dir: 1 | -1): number {
  return clampPct(n + dir * 5);
}
