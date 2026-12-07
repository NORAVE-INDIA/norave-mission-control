import type { NextConfig } from "next";

import { securityHeaders } from "./src/lib/security-headers";

const nextConfig: NextConfig = {
  // Small self contained server for the Docker image (Cloud Run).
  output: "standalone",
  // Local development only: lets a phone on the same Wi-Fi (192.168.x.x) open the dev site and run it.
  // Without this the dev server refuses the page's scripts from that address and nothing responds to taps.
  allowedDevOrigins: ["192.168.*.*", "10.*.*.*", "*.local"],
  // The Next.js "N" badge sits over the bottom left corner on phones (over the theme button).
  devIndicators: false,
  // Pages do not announce the framework they run on.
  poweredByHeader: false,
  cacheComponents: true,
  partialPrefetching: true,
  experimental: {
    // Image processing can take up to a minute. Without this the local dev proxy gives up after 30 seconds.
    proxyTimeout: 60_000,
    // Mission Control loads its data in the browser after sign in, so the development check for instant
    // navigation has nothing to measure and only drops each page with an error. Check just the pages that ask.
    instantInsights: { validationLevel: "manual-warning" },
  },
  // Framing, type sniffing, referrer and device rules on every page (see src/lib/security-headers.ts).
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders(process.env.NODE_ENV === "development", process.env.NEXT_PUBLIC_API_URL) }];
  },
  // The browser talks to the API on this site's own address, so login cookies stay first party
  // and no credentialed cross origin requests are needed.
  async rewrites() {
    const api = process.env.API_URL_INTERNAL || "http://localhost:8200";
    // Same paths the staging Cloudflare Worker sends to the API.
    return [
      { source: "/v1/:path*", destination: `${api}/v1/:path*` },
      { source: "/health", destination: `${api}/health` },
      { source: "/ready", destination: `${api}/ready` },
      // Mission Control by MCP (Phase 18): apps call /mcp and the OAuth token endpoint, and read the two metadata files.
      { source: "/mcp", destination: `${api}/mcp` },
      { source: "/oauth/:path*", destination: `${api}/oauth/:path*` },
      { source: "/.well-known/oauth-authorization-server", destination: `${api}/.well-known/oauth-authorization-server` },
      { source: "/.well-known/oauth-protected-resource/:path*", destination: `${api}/.well-known/oauth-protected-resource/:path*` },
      { source: "/.well-known/oauth-protected-resource", destination: `${api}/.well-known/oauth-protected-resource` },
    ];
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
