/**
 * An authenticator code works only once, so a code asked for right after
 * another one was accepted is refused until the app shows the next code.
 * The time of the last accepted code is kept for the browser tab, because
 * signing in ends in a full page load.
 */
const KEY = "mc.lastCodeAt";
export const CODE_WINDOW_MS = 30_000;

export function markCodeAccepted(now: number = Date.now()) {
  try {
    sessionStorage.setItem(KEY, String(now));
  } catch {
    // Private mode or blocked storage: the hint is simply skipped.
  }
}

export function codeAcceptedRecently(now: number = Date.now()): boolean {
  try {
    const at = Number(sessionStorage.getItem(KEY));
    return Number.isFinite(at) && at > 0 && now - at >= 0 && now - at < CODE_WINDOW_MS;
  } catch {
    return false;
  }
}
