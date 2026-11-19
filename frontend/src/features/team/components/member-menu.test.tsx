import { describe, expect, it } from "vitest";

import type { Member } from "../api/schemas";

import { actionsFor } from "./member-menu";

const member = (status: Member["status"]): Member => ({
  id: "m1",
  full_name: "Test Person",
  email: "test@example.test",
  role: "editor",
  status,
  two_factor: true,
  last_login_at: null,
  created_at: "2026-11-15T10:00:00Z",
});

describe("actionsFor", () => {
  it("offers delete for good only on a disabled member, and only to an owner", () => {
    expect(actionsFor(member("disabled"), true)).toEqual(["role", "enable", "delete"]);
    expect(actionsFor(member("disabled"), false)).toEqual(["role", "enable"]);
    expect(actionsFor(member("active"), true)).toEqual(["role", "reset", "password", "disable"]);
    expect(actionsFor(member("invited"), true)).toEqual(["role", "invite", "disable"]);
  });

  it("offers a password reset only to someone who has joined and is active", () => {
    expect(actionsFor(member("active"))).toContain("reset");
    expect(actionsFor(member("invited"))).not.toContain("reset");
    expect(actionsFor(member("disabled"))).not.toContain("reset");
  });
});
