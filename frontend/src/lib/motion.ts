/** Motion tokens for motion/react, mirroring the CSS variables in tokens.css. */
/** Entering: starts at once and settles softly (ease out). */
export const ease = [0.22, 1, 0.36, 1] as const;
/** Moving and leaving: eases in and out (owner, 18 Dec 2026). */
export const easeInOut = [0.65, 0, 0.35, 1] as const;

export const duration = {
  fast: 0.16,
  base: 0.32,
  slow: 0.7,
  /** dropdowns unfolding */
  menu: 0.22,
} as const;

export const fadeUp = {
  hidden: { opacity: 0, y: 12 },
  show: { opacity: 1, y: 0 },
} as const;
