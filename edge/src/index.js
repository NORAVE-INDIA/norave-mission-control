/**
 * Cloudflare Worker in front of Cloud Run. Every visitor reaches the app
 * through here: API paths go to the API service, everything else to the
 * website. The Worker adds the origin secret (without it both services answer
 * 403) and the visitor's real address, and drops any copies a visitor sent.
 */

import { isListen, listen } from "./listen.js";

export const ORIGIN_HEADER = "x-norave-origin";
export const CLIENT_IP_HEADER = "x-norave-client-ip";
// /mcp, /oauth and the two OAuth metadata files are Mission Control by MCP (Phase 18): apps connect with their own
// tokens, which the API checks.
const API_PREFIXES = ["/v1", "/health", "/ready", "/mcp", "/oauth"];
const API_FILES = ["/.well-known/oauth-authorization-server", "/.well-known/oauth-protected-resource"];

/** True when a path belongs to the API service. */
export function isApiPath(pathname) {
  return API_PREFIXES.concat(API_FILES).some((p) => pathname === p || pathname.startsWith(`${p}/`));
}

export const LIVE_GATE_HEADER = "x-norave-live-gate";

/**
 * Live updates (S12g): a signed in tab opens /live and joins the Mission Control room of norave-live, which passes it
 * a short note whenever something changes. The session is checked with the API first, using the visitor's own cookie;
 * the gate secret is added here and never taken from the visitor.
 */
async function joinLive(request, env, url) {
  if (!env.LIVE || !env.LIVE_GATE) return new Response("Live updates are not set up.", { status: 404 });
  let check;
  try {
    check = await fetch(new URL("/v1/auth/session", env.API_ORIGIN), {
      headers: {
        cookie: request.headers.get("cookie") ?? "",
        [ORIGIN_HEADER]: env.ORIGIN_SECRET,
        [CLIENT_IP_HEADER]: request.headers.get("cf-connecting-ip") ?? "",
        "x-forwarded-host": url.host,
        "x-forwarded-proto": "https",
      },
      signal: AbortSignal.timeout(5000),
    });
  } catch {
    return new Response("Live updates are not reachable just now.", { status: 503 });
  }
  if (check.status !== 200) return new Response("Sign in to Mission Control first.", { status: 401 });
  const headers = new Headers(request.headers);
  headers.set(LIVE_GATE_HEADER, env.LIVE_GATE);
  headers.delete("cookie");
  return env.LIVE.fetch(new Request("https://live/connect?room=mc", { method: "GET", headers }));
}

export default {
  async fetch(request, env) {
    if (!env.ORIGIN_SECRET || !env.API_ORIGIN || !env.WEB_ORIGIN) {
      return new Response("This site is being set up. Please try again soon.", { status: 503 });
    }
    const url = new URL(request.url);
    if (url.pathname === "/live" && request.headers.get("upgrade") === "websocket") return joinLive(request, env, url);
    // An app's MCP update stream is held here, on the live rooms (Phase 18).
    if (isListen(request)) {
      return listen(request, env, { [ORIGIN_HEADER]: env.ORIGIN_SECRET, [CLIENT_IP_HEADER]: request.headers.get("cf-connecting-ip") ?? "" });
    }
    const upstreamBase = isApiPath(url.pathname) ? env.API_ORIGIN : env.WEB_ORIGIN;
    const upstream = new URL(url.pathname + url.search, upstreamBase);

    const headers = new Headers(request.headers);
    headers.delete("host");
    headers.set(ORIGIN_HEADER, env.ORIGIN_SECRET);
    headers.set(CLIENT_IP_HEADER, request.headers.get("cf-connecting-ip") ?? "");
    headers.set("x-forwarded-host", url.host);
    headers.set("x-forwarded-proto", "https");

    const hasBody = request.method !== "GET" && request.method !== "HEAD";
    const res = await fetch(upstream, {
      method: request.method,
      headers,
      body: hasBody ? request.body : undefined,
      redirect: "manual",
    });

    // Keep redirects on this address, never the run.app one.
    const location = res.headers.get("location");
    if (location) {
      const target = new URL(location, upstream);
      if (target.origin === upstream.origin) {
        const out = new Response(res.body, res);
        out.headers.set("location", url.origin + target.pathname + target.search + target.hash);
        return out;
      }
    }
    return res;
  },
};
