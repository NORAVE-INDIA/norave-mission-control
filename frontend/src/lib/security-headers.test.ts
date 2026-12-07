import { describe, expect, it } from "vitest";

import { securityHeaders } from "./security-headers";

const byName = (dev: boolean, api = "same-origin") => Object.fromEntries(securityHeaders(dev, api).map((h) => [h.key, h.value]));
const directive = (dev: boolean, name: string, api?: string) =>
  byName(dev, api)["Content-Security-Policy"].split("; ").find((d) => d.startsWith(name + " ")) ?? "";

describe("securityHeaders", () => {
  it("lets only Mission Control frame its own pages", () => {
    const h = byName(false);
    expect(h["X-Frame-Options"]).toBe("SAMEORIGIN");
    expect(h["Content-Security-Policy"]).toContain("frame-ancestors 'self'");
    expect(h["Content-Security-Policy"]).toContain("object-src 'none'");
    expect(h["Content-Security-Policy"]).toContain("form-action 'self'");
  });

  it("keeps the type, referrer and device rules everywhere", () => {
    for (const dev of [true, false]) {
      const h = byName(dev);
      expect(h["X-Content-Type-Options"]).toBe("nosniff");
      expect(h["Referrer-Policy"]).toBe("strict-origin-when-cross-origin");
      expect(h["Permissions-Policy"]).toBe("camera=(self), microphone=(), geolocation=()");
    }
  });

  it("keeps other sites out of Mission Control's tabs and files", () => {
    for (const dev of [true, false]) {
      const h = byName(dev);
      expect(h["Cross-Origin-Opener-Policy"]).toBe("same-origin");
      expect(h["Cross-Origin-Resource-Policy"]).toBe("same-origin");
      expect(h["Cross-Origin-Embedder-Policy"]).toBeUndefined();
    }
  });

  it("asks for https only outside a local run", () => {
    expect(byName(false)["Strict-Transport-Security"]).toBe("max-age=63072000; includeSubDomains");
    expect(byName(true)["Strict-Transport-Security"]).toBeUndefined();
  });

  // Opening check 2 (S14b): scripts only from Mission Control and Cloudflare's robot check, never any other site.
  it("lets scripts come only from Mission Control and the robot check", () => {
    expect(directive(false, "script-src")).toBe("script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' https://challenges.cloudflare.com");
    expect(directive(false, "default-src")).toBe("default-src 'self'");
    expect(directive(false, "frame-src")).toBe("frame-src 'self' https://challenges.cloudflare.com");
  });

  it("talks only to its API and the photo store's uploads", () => {
    expect(directive(false, "connect-src")).toBe("connect-src 'self' https://*.r2.cloudflarestorage.com");
    expect(directive(false, "connect-src", "https://api.example.invalid/v1")).toBe("connect-src 'self' https://api.example.invalid https://*.r2.cloudflarestorage.com");
  });

  it("allows the development server's live reload and error overlay only on a local run", () => {
    expect(directive(true, "script-src")).toContain("'unsafe-eval'");
    expect(directive(true, "connect-src")).toContain("ws:");
    expect(directive(false, "script-src")).not.toContain("'unsafe-eval'");
  });
});
