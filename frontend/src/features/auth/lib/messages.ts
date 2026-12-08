import { ApiError, errorMessage } from "@/lib/api/client";
import { formatClock } from "@/lib/format";

import { codeAcceptedRecently } from "./code-clock";
import { passkeyProblem } from "./passkey";

/** "Try again at 3:45 PM" from a number of seconds to wait. */
export function tryAgainAt(seconds: number | undefined, now: Date = new Date()): string {
  if (!seconds) return "Please try again in a few minutes.";
  return `Please try again at ${formatClock(new Date(now.getTime() + seconds * 1000))}.`;
}

/** Plain words for a sign in problem. Locked and rate limited answers say when to come back. */
export function signInMessage(e: unknown, now: Date = new Date()): string {
  const device = passkeyProblem(e);
  if (device) return device;
  if (e instanceof ApiError) {
    if (e.code === "ACCOUNT_LOCKED") return `Too many wrong tries, so this account is locked for a while. ${tryAgainAt(e.retryAfter, now)}`;
    if (e.code === "RATE_LIMITED") return `Too many tries from this device. ${tryAgainAt(e.retryAfter, now)}`;
  }
  return errorMessage(e);
}

export const CODE_ONCE_MESSAGE = "Codes work once. Wait for the next code in your app.";

/** Plain words for a refused step up. A used code right after sign in needs the next code. */
export function stepUpMessage(e: unknown, usedAuthenticatorCode: boolean, now: number = Date.now()): string {
  if (usedAuthenticatorCode && e instanceof ApiError && e.status === 401 && e.code === "INVALID_CODE" && codeAcceptedRecently(now)) return CODE_ONCE_MESSAGE;
  return passkeyProblem(e) ?? errorMessage(e);
}
