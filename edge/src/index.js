/**
 * Cloudflare Worker in front of Cloud Run. Every visitor reaches the app
 * through here: API paths go to the API service, everything else to the
 * website. The Worker adds the origin secret (without it both services answer
 * 403) and the visitor's real address, and drops any copies a visitor sent.
 */

export const ORIGIN_HEADER = "x-norave-origin";
export const CLIENT_IP_HEADER = "x-norave-client-ip";
const API_PREFIXES = ["/v1", "/healthz", "/readyz"];

/** True when a path belongs to the API service. */
export function isApiPath(pathname) {
  return API_PREFIXES.some((p) => pathname === p || pathname.startsWith(`${p}/`));
}

export default {
  async fetch(request, env) {
    if (!env.ORIGIN_SECRET || !env.API_ORIGIN || !env.WEB_ORIGIN) {
      return new Response("This site is being set up. Please try again soon.", { status: 503 });
    }
    const url = new URL(request.url);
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
