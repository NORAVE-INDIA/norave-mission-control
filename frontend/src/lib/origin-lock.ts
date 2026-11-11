import { timingSafeEqual } from "node:crypto";

/** Added by our Cloudflare Worker to every request it passes on. */
export const ORIGIN_HEADER = "x-norave-origin";

/**
 * True when a request may be served. With no secret set (local development)
 * everything is allowed, unless the app runs as staging or production, where
 * a missing secret refuses everything rather than silently opening up.
 */
export function originAllowed(got: string | null, secret: string | undefined, appEnv: string | undefined): boolean {
  if (!secret) return appEnv !== "staging" && appEnv !== "production";
  if (!got) return false;
  const a = Buffer.from(got);
  const b = Buffer.from(secret);
  return a.length === b.length && timingSafeEqual(a, b);
}

/** Headers for server side calls to our own API's run.app address. */
export function originHeaders(secret: string | undefined): Record<string, string> {
  return secret ? { [ORIGIN_HEADER]: secret } : {};
}
