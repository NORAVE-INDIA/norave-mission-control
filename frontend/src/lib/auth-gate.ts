import { loginUrl } from "@/lib/login-url";

/** The sign in cookie set by the API. Only its presence is checked here, the API checks it for real. */
export const SESSION_COOKIE = "__Host-mc_session";

/**
 * Pages anyone may open without signing in: the sign in pages, invites, the
 * warm up route, the API (which does its own checks), Next internals and
 * static files.
 */
export function isPublicPath(pathname: string): boolean {
  if (pathname === "/login" || pathname.startsWith("/login/")) return true;
  if (pathname === "/invite" || pathname.startsWith("/invite/")) return true;
  if (pathname.startsWith("/reset/")) return true;
  if (pathname.startsWith("/api/warm") || pathname.startsWith("/_next/") || pathname.startsWith("/v1/")) return true;
  if (pathname === "/health" || pathname === "/ready") return true;
  // Apps connecting by MCP (Phase 18) carry a bearer token, not the cookie; the API checks it.
  if (pathname === "/mcp" || pathname === "/oauth/token" || pathname.startsWith("/.well-known/oauth-")) return true;
  // The Approve page keeps the key after # before it sends a signed out member to sign in, so it opens first.
  if (pathname === "/approve") return true;
  // The Builds page is a local tool: open without signing in, and only under `next dev` on the owner's Mac.
  if (process.env.NODE_ENV === "development" && (pathname === "/builds" || pathname === "/api/builds" || pathname.startsWith("/api/builds/"))) return true;
  const last = pathname.split("/").pop() ?? "";
  return last.includes(".");
}

/** Where to send a signed out visitor, remembering the page they wanted. */
export function loginRedirectPath(pathname: string, search: string): string {
  return loginUrl(pathname + search);
}
