/**
 * Handheld scanners (USB or Bluetooth) type the digits very fast and press Enter (Phase 1). A person never types 8 or more
 * digits that fast, so speed alone tells a scan from typing; a slow key starts over.
 */

/** Longest gap between two digits of one scan. Scanners send a key every few milliseconds. */
export const SCAN_GAP_MS = 40;
/** Longest wait for the Enter that ends a scan; some scanners pause a little before it. */
export const SCAN_END_MS = 100;
const MIN_DIGITS = 8;
const MAX_DIGITS = 14;

export type HandheldReader = {
  /** One key as typed, with its event time. Answers the digits when this key ends a scan. */
  key: (key: string, at: number) => string | null;
};

export function createHandheldReader(): HandheldReader {
  let digits = "";
  let last = 0;
  return {
    key(key, at) {
      const gap = at - last;
      last = at;
      if (key === "Enter") {
        const done = digits.length >= MIN_DIGITS && digits.length <= MAX_DIGITS && gap <= SCAN_END_MS ? digits : null;
        digits = "";
        return done;
      }
      if (!/^\d$/.test(key)) {
        digits = "";
        return null;
      }
      digits = digits !== "" && gap <= SCAN_GAP_MS ? digits + key : key;
      return null;
    },
  };
}

/** A key typed into a box belongs to the box: the scanner's digits then land there, and its Enter submits it. */
export function typingInBox(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName);
}

type Target = (code: string) => void;
const targets: Target[] = [];

/**
 * Where a handheld scan goes while something that reads codes is open (the scanner, Stock in, Count arrival): the
 * newest one wins. Answers the function that removes it again.
 */
export function pushScanTarget(t: Target): () => void {
  targets.push(t);
  return () => {
    const i = targets.lastIndexOf(t);
    if (i >= 0) targets.splice(i, 1);
  };
}

/** The open reader a scan goes to, or null when nothing is open (the scan then opens Find). */
export function currentScanTarget(): Target | null {
  return targets.at(-1) ?? null;
}
