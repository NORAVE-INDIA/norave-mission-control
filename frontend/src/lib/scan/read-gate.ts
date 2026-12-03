import { readBarcode } from "@/lib/barcode";

/** A code as a reader saw it, with where it sat in the picture (0 to 1 across and down), when the reader says so. */
export type Seen = { raw: string; x?: number; y?: number };

/** How long one held label counts as one read. A phone held still never counts a piece five times. */
export const REPEAT_MS = 800;

/**
 * Decides when a camera reading counts (S17b): the same valid code seen in two frames in a row, the one nearest the
 * middle when several are in view, and never the same code again until it has left the picture for a moment.
 * Works on readings only, so it is tested without a camera.
 */
export function createReadGate(now: () => number = () => Date.now()) {
  let candidate = "";
  let accepted = "";
  let lastSeenAt = 0;
  return {
    /** Feeds one frame's readings; answers the code once it counts, else "". */
    frame(seen: Seen[]): string {
      const code = nearestValid(seen);
      const t = now();
      if (code === "") {
        candidate = "";
        if (t - lastSeenAt > REPEAT_MS) accepted = "";
        return "";
      }
      lastSeenAt = t;
      if (code === accepted) return "";
      if (code !== candidate) {
        candidate = code;
        return "";
      }
      candidate = "";
      accepted = code;
      return code;
    },
  };
}

/** The valid code nearest the middle of the picture, as a 13 digit code, or "" when none is valid. */
export function nearestValid(seen: Seen[]): string {
  let best = "";
  let bestDistance = Infinity;
  for (const s of seen) {
    const { code } = readBarcode(s.raw);
    if (!code) continue;
    const d = s.x === undefined || s.y === undefined ? 1 : (s.x - 0.5) ** 2 + (s.y - 0.5) ** 2;
    if (d < bestDistance) {
      best = code;
      bestDistance = d;
    }
  }
  return best;
}

/**
 * Whether the view should be flipped like a mirror. A camera facing the person (a laptop's, a phone's front one) is
 * flipped so aiming feels natural; a phone's back camera is not. A computer often does not say which way its camera
 * faces, so with no answer the view starts flipped. A choice made with Flip view wins. Only the view is flipped,
 * never the picture the reader reads.
 */
export function mirrorFor(facing: string | undefined, saved: "flip" | "plain" | null): boolean {
  if (saved) return saved === "flip";
  return facing !== "environment";
}
