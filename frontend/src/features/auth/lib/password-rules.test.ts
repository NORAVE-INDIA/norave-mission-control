import { describe, expect, it } from "vitest";

import { checkPassword, emailLocalPart, passwordAcceptable } from "./password-rules";

describe("password rules", () => {
  it("takes the first part of the email, lower case", () => {
    expect(emailLocalPart("Simran.D@Gmail.com")).toBe("simran.d");
  });
  it("needs 12 to 128 characters", () => {
    expect(checkPassword("short", "a@b.co")[0].met).toBe(false);
    expect(checkPassword("a".repeat(12), "x@b.co")[0].met).toBe(true);
    expect(checkPassword("a".repeat(128), "x@b.co")[0].met).toBe(true);
    expect(checkPassword("a".repeat(129), "x@b.co")[0].met).toBe(false);
  });
  it("must not contain the email's first part, in any case", () => {
    expect(checkPassword("My-Akash-Boparai-1", "akash@norave.in")[1].met).toBe(false);
    expect(checkPassword("AKASH is great 123", "akash@norave.in")[1].met).toBe(false);
    expect(checkPassword("Quiet-river-lamp-92", "akash@norave.in")[1].met).toBe(true);
  });
  it("shows no rule as met for an empty password", () => {
    expect(checkPassword("", "a@b.co").every((r) => !r.met)).toBe(true);
  });
  it("counts by character like the server, so six emoji are not twelve", () => {
    expect(passwordAcceptable("🤠🤠🤠🤠🤠🤠", "akash@norave.in")).toBe(false);
    expect(passwordAcceptable("🤠🤠🤠🤠🤠🤠🤠🤠🤠🤠🤠🤠", "akash@norave.in")).toBe(true);
  });
  it("accepts only when every rule is met", () => {
    expect(passwordAcceptable("Quiet-river-lamp-92", "akash@norave.in")).toBe(true);
    expect(passwordAcceptable("akash-akash-akash", "akash@norave.in")).toBe(false);
  });
});
