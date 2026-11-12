import { NextRequest } from "next/server";
import { describe, expect, it } from "vitest";

import { proxy } from "./proxy";

function request(path: string, cookie?: string) {
  return new NextRequest(new URL(path, "http://localhost:3200"), {
    headers: cookie ? { cookie } : undefined,
  });
}

describe("proxy", () => {
  it("sends a signed out visitor to sign in with an absolute address and the page they wanted", () => {
    const res = proxy(request("/team?page=2"));
    expect(res.status).toBe(307);
    expect(res.headers.get("location")).toBe("http://localhost:3200/login?next=%2Fteam%3Fpage%3D2");
    expect(res.headers.get("cache-control")).toBe("no-store");
  });

  it("lets the sign in page and the API through without a session", () => {
    expect(proxy(request("/login")).headers.get("location")).toBeNull();
    expect(proxy(request("/v1/auth/session")).headers.get("location")).toBeNull();
  });

  it("lets a visitor with the session cookie reach the page (the API checks it for real)", () => {
    const res = proxy(request("/team", "__Host-mc_session=abc"));
    expect(res.headers.get("location")).toBeNull();
    expect(res.status).toBe(200);
  });
});
