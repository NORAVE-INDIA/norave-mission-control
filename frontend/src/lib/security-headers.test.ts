import { describe, expect, it } from "vitest";

import { securityHeaders } from "./security-headers";

const byName = (dev: boolean) => Object.fromEntries(securityHeaders(dev).map((h) => [h.key, h.value]));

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
      expect(h["Permissions-Policy"]).toBe("camera=(), microphone=(), geolocation=()");
    }
  });

  it("asks for https only outside a local run", () => {
    expect(byName(false)["Strict-Transport-Security"]).toBe("max-age=63072000; includeSubDomains");
    expect(byName(true)["Strict-Transport-Security"]).toBeUndefined();
  });

  it("does not yet set a script policy, which would need nonces", () => {
    expect(byName(false)["Content-Security-Policy"]).not.toContain("script-src");
  });
});
