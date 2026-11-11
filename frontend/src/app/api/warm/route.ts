import { connection } from "next/server";

import { serverEnv as env } from "@/lib/server-env";
import { originHeaders } from "@/lib/origin-lock";

/**
 * Keep warm: a Cloud Scheduler job calls this every 5 minutes through
 * Cloudflare, which wakes this website and, through it, the Mission Control API's
 * /healthz. Never touches the database, so Neon still sleeps.
 */
export async function GET() {
  await connection();
  const started = Date.now();
  let api: "ok" | "down" = "down";
  try {
    const res = await fetch(new URL("/healthz", env.API_URL_INTERNAL), {
      headers: originHeaders(env.ORIGIN_SECRET),
      cache: "no-store",
      signal: AbortSignal.timeout(5000),
    });
    api = res.ok ? "ok" : "down";
  } catch {
    api = "down";
  }
  return Response.json(
    { web: "ok", api, ms: Date.now() - started },
    { status: api === "ok" ? 200 : 503, headers: { "cache-control": "no-store" } },
  );
}
