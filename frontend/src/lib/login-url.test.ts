import { describe, expect, it } from "vitest";

import { loginUrl, safeNext } from "./login-url";

describe("safeNext", () => {
  it.each([
    "/\t/evil.com",
    "/\n/evil.com",
    "/\r/evil.com",
    "//evil.com",
    "/\\evil.com",
    "/%2F/evil.com",
    "/%5Cevil.com",
    "https://evil.com",
    "javascript:alert(1)",
    "evil.com",
    "/ /evil.com",
    "",
  ])("sends %j to the home page", (bad) => {
    expect(safeNext(bad)).toBe("/");
  });
  it("defaults to the home page", () => {
    expect(safeNext(null)).toBe("/");
    expect(safeNext(undefined)).toBe("/");
  });
  it("keeps good paths with query and hash", () => {
    expect(safeNext("/team")).toBe("/team");
    expect(safeNext("/team?x=1&y=2")).toBe("/team?x=1&y=2");
    expect(safeNext("/audit?page=2#top")).toBe("/audit?page=2#top");
  });
  it("builds the sign in address from a safe path only", () => {
    expect(loginUrl("/team?x=1")).toBe("/login?next=%2Fteam%3Fx%3D1");
    expect(loginUrl("/\t/evil.com")).toBe("/login");
  });
});
