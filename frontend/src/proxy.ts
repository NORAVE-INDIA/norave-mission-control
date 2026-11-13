import { type NextRequest, NextResponse } from "next/server";

import { SESSION_COOKIE, isPublicPath, loginRedirectPath } from "@/lib/auth-gate";
import { ORIGIN_HEADER, originAllowed } from "@/lib/origin-lock";

/**
 * Origin lock: the website only answers requests that came through our
 * Cloudflare Worker, so its public run.app address cannot bypass Cloudflare.
 * Then, every page except the sign in pages needs the session cookie, so
 * a signed out visitor is sent to sign in without the page being built.
 * The API still checks the session for real on every call.
 */
export function proxy(request: NextRequest) {
  if (originAllowed(request.headers.get(ORIGIN_HEADER), process.env.ORIGIN_SECRET, process.env.APP_ENV)) {
    const { pathname, search } = request.nextUrl;
    if (!isPublicPath(pathname) && !request.cookies.has(SESSION_COOKIE)) {
      // Next needs an absolute address here. On staging the Cloudflare Worker
      // rewrites any run.app Location back to the public address.
      const res = NextResponse.redirect(new URL(loginRedirectPath(pathname, search), request.url), 307);
      res.headers.set("cache-control", "no-store");
      return res;
    }
    return NextResponse.next();
  }
  return new NextResponse("This address only answers through Mission Control.", {
    status: 403,
    headers: { "content-type": "text/plain; charset=utf-8", "cache-control": "no-store" },
  });
}

/**
 * The brand photographs in public/brand skip the origin lock. The image resizer fetches them from
 * this same server without the Worker's header, so locking them left the dashboard and sign in
 * photographs blank on staging. They are the same public photographs the sign in page shows.
 */
export const config = {
  matcher: ["/((?!brand/).*)"],
};
