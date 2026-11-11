import { type NextRequest, NextResponse } from "next/server";

import { ORIGIN_HEADER, originAllowed } from "@/lib/origin-lock";

/**
 * Origin lock: the website only answers requests that came through our
 * Cloudflare Worker, so its public run.app address cannot bypass Cloudflare.
 */
export function proxy(request: NextRequest) {
  if (originAllowed(request.headers.get(ORIGIN_HEADER), process.env.ORIGIN_SECRET, process.env.APP_ENV)) {
    return NextResponse.next();
  }
  return new NextResponse("This address only answers through Mission Control.", {
    status: 403,
    headers: { "content-type": "text/plain; charset=utf-8", "cache-control": "no-store" },
  });
}
