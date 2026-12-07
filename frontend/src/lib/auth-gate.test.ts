import { describe, expect, it, vi } from "vitest";

import { isPublicPath, loginRedirectPath } from "./auth-gate";

describe("auth gate", () => {
  it("lets the sign in pages, invites, warm up, the API and static files through", () => {
    for (const p of ["/login", "/login/verify", "/invite/abc123", "/api/warm", "/_next/static/x.js", "/v1/auth/login", "/favicon.ico", "/icon.svg"]) {
      expect(isPublicPath(p), p).toBe(true);
    }
  });
  it("lets apps reach MCP and its sign in addresses, which check their own tokens", () => {
    for (const p of ["/mcp", "/oauth/token", "/.well-known/oauth-authorization-server", "/.well-known/oauth-protected-resource/mcp", "/approve"]) {
      expect(isPublicPath(p), p).toBe(true);
    }
  });
  it("keeps every other page behind sign in", () => {
    for (const p of ["/", "/team", "/audit", "/account", "/loginx", "/invites", "/products/12", "/connect", "/mcpx", "/oauth/other", "/approvex", "/approve/x"]) {
      expect(isPublicPath(p), p).toBe(false);
    }
  });
  it("remembers where the visitor was going", () => {
    expect(loginRedirectPath("/audit", "?page=2")).toBe("/login?next=%2Faudit%3Fpage%3D2");
    expect(loginRedirectPath("/", "")).toBe("/login");
  });
  it("never sends the visitor to another site after sign in", () => {
    expect(loginRedirectPath("//evil.com", "")).toBe("/login");
    expect(loginRedirectPath("/\t/evil.com", "")).toBe("/login");
  });
  it("opens the Builds page without sign in only on a local run", () => {
    vi.stubEnv("NODE_ENV", "development");
    expect(isPublicPath("/builds")).toBe(true);
    expect(isPublicPath("/api/builds")).toBe(true);
    expect(isPublicPath("/api/builds/stream")).toBe(true);
    expect(isPublicPath("/api/buildsx")).toBe(false);
    vi.stubEnv("NODE_ENV", "production");
    expect(isPublicPath("/api/builds/stream")).toBe(false);
    expect(isPublicPath("/builds")).toBe(false);
    expect(isPublicPath("/api/builds")).toBe(false);
    vi.unstubAllEnvs();
  });
  it("lets a signed out visitor reach the forgot password and reset pages", () => {
    expect(isPublicPath("/login/forgot")).toBe(true);
    expect(isPublicPath("/reset/abc123")).toBe(true);
    expect(isPublicPath("/reset")).toBe(false);
  });
});
