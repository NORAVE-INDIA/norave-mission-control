import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Small self contained server for the Docker image (Cloud Run).
  output: "standalone",
  cacheComponents: true,
  partialPrefetching: true,
  // Image processing can take up to a minute. Without this the local dev proxy gives up after 30 seconds.
  experimental: { proxyTimeout: 60_000 },
  // The browser talks to the API on this site's own address, so login cookies stay first party
  // and no credentialed cross origin requests are needed.
  async rewrites() {
    const api = process.env.API_URL_INTERNAL || "http://localhost:8200";
    // Same paths the staging Cloudflare Worker sends to the API.
    return [
      { source: "/v1/:path*", destination: `${api}/v1/:path*` },
      { source: "/health", destination: `${api}/health` },
      { source: "/ready", destination: `${api}/ready` },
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
