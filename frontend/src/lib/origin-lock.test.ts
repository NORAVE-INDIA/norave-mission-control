import { describe, expect, it } from "vitest";

import { ORIGIN_HEADER, originAllowed, originHeaders } from "./origin-lock";

const secret = "s".repeat(40);

describe("originAllowed", () => {
  it.each([
    ["no secret in development", null, undefined, "development", true],
    ["no secret and no env", null, undefined, undefined, true],
    ["no secret in staging fails closed", secret, undefined, "staging", false],
    ["no secret in production fails closed", secret, undefined, "production", false],
    ["missing header", null, secret, "staging", false],
    ["wrong header", "nope", secret, "staging", false],
    ["longer header", `${secret}x`, secret, "staging", false],
    ["right header", secret, secret, "production", true],
  ])("%s", (_name, got, s, env, want) => {
    expect(originAllowed(got, s, env)).toBe(want);
  });
});

describe("originHeaders", () => {
  it("adds the header only when a secret is set", () => {
    expect(originHeaders(undefined)).toEqual({});
    expect(originHeaders(secret)).toEqual({ [ORIGIN_HEADER]: secret });
  });
});
