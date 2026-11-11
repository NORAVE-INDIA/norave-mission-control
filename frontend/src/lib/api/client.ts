import { z } from "zod";

import { env } from "@/lib/env";

export const apiErrorSchema = z.object({
  error: z.object({
    code: z.string(),
    message: z.string(),
    fields: z.record(z.string(), z.string()).optional(),
    request_id: z.string().optional(),
  }),
});

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestId?: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

const TIMEOUT_MS = 10_000;

/** Full address of an API path, from the browser. */
export function apiUrl(path: string): string {
  const base = env.NEXT_PUBLIC_API_URL === "same-origin" ? window.location.origin : env.NEXT_PUBLIC_API_URL;
  return new URL(path, base).toString();
}

/** The one way the browser talks to the Mission Control API. */
export async function apiGet<T>(path: string, schema: z.ZodType<T>, signal?: AbortSignal): Promise<T> {
  let res: Response;
  try {
    res = await fetch(apiUrl(path), {
      headers: { Accept: "application/json" },
      credentials: "include",
      signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(TIMEOUT_MS)]) : AbortSignal.timeout(TIMEOUT_MS),
    });
  } catch {
    throw new ApiError(0, "UNREACHABLE", "Mission Control's server could not be reached.");
  }
  const body: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    const parsed = apiErrorSchema.safeParse(body);
    if (parsed.success) {
      const e = parsed.data.error;
      throw new ApiError(res.status, e.code, e.message, e.request_id);
    }
    throw new ApiError(res.status, "UNKNOWN", "The server sent an unexpected answer.");
  }
  const parsed = schema.safeParse(body);
  if (!parsed.success) throw new ApiError(502, "BAD_SHAPE", "The server sent data in an unexpected shape.");
  return parsed.data;
}

/** Plain words for any error, for showing to the team. */
export function errorMessage(e: unknown): string {
  return e instanceof ApiError ? e.message : "Something went wrong. Please try again.";
}
