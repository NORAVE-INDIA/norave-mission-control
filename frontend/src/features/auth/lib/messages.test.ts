import { afterEach, describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api/client";

import { markCodeAccepted } from "./code-clock";
import { CODE_ONCE_MESSAGE, signInMessage, stepUpMessage, tryAgainAt } from "./messages";

const noon = new Date(Date.UTC(2026, 10, 12, 6, 30)); // 12:00 PM in India

describe("sign in messages", () => {
  it("says when to try again in 12 hour India time", () => {
    expect(tryAgainAt(15 * 60, noon)).toBe("Please try again at 12:15 PM.");
  });
  it("has a fallback when no wait time is given", () => {
    expect(tryAgainAt(undefined)).toBe("Please try again in a few minutes.");
  });
  it("explains a locked account", () => {
    const e = new ApiError(429, "ACCOUNT_LOCKED", "x", undefined, undefined, 900);
    expect(signInMessage(e, noon)).toContain("locked");
    expect(signInMessage(e, noon)).toContain("12:15 PM");
  });
  it("explains a rate limit", () => {
    const e = new ApiError(429, "RATE_LIMITED", "x", undefined, undefined, 60);
    expect(signInMessage(e, noon)).toContain("Too many tries");
  });
  it("uses the server's words for anything else", () => {
    expect(signInMessage(new ApiError(401, "INVALID_CREDENTIALS", "That email and password do not match."))).toBe("That email and password do not match.");
    expect(signInMessage(new Error("boom"))).toBe("Something went wrong. Please try again.");
  });
});

describe("wrong password", () => {
  it("says nothing about locking when the answer is a plain 401", () => {
    const e = new ApiError(401, "INVALID_CREDENTIALS", "That email and password do not match.");
    expect(signInMessage(e)).toBe("That email and password do not match.");
    expect(signInMessage(e)).not.toContain("locked");
  });
});

describe("step up messages", () => {
  afterEach(() => sessionStorage.clear());
  const bad = new ApiError(401, "INVALID_CODE", "That code is not right.");

  it("asks for the next code right after a code was accepted", () => {
    markCodeAccepted(1_000_000);
    expect(stepUpMessage(bad, true, 1_029_000)).toBe(CODE_ONCE_MESSAGE);
  });
  it("uses the server's words after 30 seconds", () => {
    markCodeAccepted(1_000_000);
    expect(stepUpMessage(bad, true, 1_030_000)).toBe("That code is not right.");
  });
  it("uses the server's words when no code was entered lately", () => {
    expect(stepUpMessage(bad, true, 1_000_000)).toBe("That code is not right.");
  });
  it("does not blame the app code when a recovery code was used", () => {
    markCodeAccepted(1_000_000);
    expect(stepUpMessage(bad, false, 1_001_000)).toBe("That code is not right.");
  });
  it("only changes INVALID_CODE answers", () => {
    markCodeAccepted(1_000_000);
    expect(stepUpMessage(new ApiError(429, "RATE_LIMITED", "Slow down."), true, 1_001_000)).toBe("Slow down.");
  });
});
