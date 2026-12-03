import { z } from "zod";

import { env } from "@/lib/env";
import { loginUrl, safeNext } from "@/lib/login-url";

export { loginUrl, safeNext };

export const apiErrorSchema = z.object({
  error: z.object({
    code: z.string(),
    message: z.string(),
    // Most values are sentences. `items` (NOT_READY) is a list, read by the publish dialog.
    fields: z.record(z.string(), z.unknown()).optional(),
    request_id: z.string().optional(),
  }),
});

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestId?: string,
    /** Field errors from the server, keyed by field name. */
    readonly fields?: Record<string, string>,
    /** Seconds to wait, from the Retry-After header on 429 answers. */
    readonly retryAfter?: number,
    /** The list a NOT_READY answer carries in fields.items, not yet checked. */
    readonly items?: unknown,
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

type Method = "GET" | "POST" | "PATCH" | "PUT" | "DELETE";

type RequestOptions = {
  signal?: AbortSignal;
  /** Send the person to sign in on 401 UNAUTHENTICATED. The session check itself turns this off. */
  redirectOn401?: boolean;
  /** Longer than the usual 10 seconds, for calls that do real work on the server (image processing). */
  timeoutMs?: number;
  /** Extra headers, for example Idempotency-Key on price and stock changes so a retry never repeats them. */
  headers?: Record<string, string>;
};

/** For answers with no body (204). */
export const noContent = z.null();

// The CSRF token of the current session. The session provider sets it whenever the session loads.
let csrfToken: string | null = null;
export function setCsrfToken(token: string | null) {
  csrfToken = token;
}
export function getCsrfToken(): string | null {
  return csrfToken;
}

/** A full page load, used when who is signed in changes so the app starts clean. */
export function hardNavigate(to: string) {
  window.location.assign(safeNext(to));
}

/** Sends the person to the sign in page, remembering where they were. */
export function redirectToLogin() {
  const { pathname, search } = window.location;
  if (pathname.startsWith("/login") || pathname.startsWith("/invite")) return;
  window.location.assign(loginUrl(pathname + search));
}

let onUnauthenticated: () => void = redirectToLogin;
export function setUnauthenticatedHandler(fn: (() => void) | null) {
  onUnauthenticated = fn ?? redirectToLogin;
}

// Opens the "enter a fresh code" dialog. Resolves true once the code was accepted.
let stepUpHandler: (() => Promise<boolean>) | null = null;
export function setStepUpHandler(fn: (() => Promise<boolean>) | null) {
  stepUpHandler = fn;
}

async function request<T>(
  method: Method,
  path: string,
  body: unknown,
  schema: z.ZodType<T>,
  opts: RequestOptions = {},
  retried = false,
): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  // A file upload (FormData) sets its own multipart Content-Type with the boundary.
  const isForm = typeof FormData !== "undefined" && body instanceof FormData;
  if (body !== undefined && !isForm) headers["Content-Type"] = "application/json";
  if (method !== "GET" && csrfToken) headers["X-CSRF-Token"] = csrfToken;
  if (opts.headers) Object.assign(headers, opts.headers);
  const timeout = AbortSignal.timeout(opts.timeoutMs ?? TIMEOUT_MS);

  let res: Response;
  try {
    res = await fetch(apiUrl(path), {
      method,
      headers,
      body: body === undefined ? undefined : isForm ? body : JSON.stringify(body),
      credentials: "include",
      signal: opts.signal ? AbortSignal.any([opts.signal, timeout]) : timeout,
    });
  } catch {
    throw new ApiError(0, "UNREACHABLE", "Mission Control's server could not be reached.");
  }
  const json: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    const parsed = apiErrorSchema.safeParse(json);
    if (!parsed.success) throw new ApiError(res.status, "UNKNOWN", "The server sent an unexpected answer.");
    const e = parsed.data.error;
    if (res.status === 401 && e.code === "UNAUTHENTICATED" && opts.redirectOn401 !== false) onUnauthenticated();
    if (res.status === 403 && e.code === "STEP_UP_REQUIRED" && !retried && stepUpHandler) {
      if (await stepUpHandler()) return request(method, path, body, schema, opts, true);
    }
    const wait = Number(res.headers.get("Retry-After"));
    const texts: Record<string, string> = {};
    for (const [name, value] of Object.entries(e.fields ?? {})) if (typeof value === "string") texts[name] = value;
    throw new ApiError(res.status, e.code, e.message, e.request_id, e.fields ? texts : undefined, Number.isFinite(wait) && wait > 0 ? wait : undefined, e.fields?.items);
  }
  const parsed = schema.safeParse(json);
  if (!parsed.success) throw new ApiError(502, "BAD_SHAPE", "The server sent data in an unexpected shape.");
  return parsed.data;
}

/** The one way the browser reads from the Mission Control API. */
export function apiGet<T>(path: string, schema: z.ZodType<T>, signal?: AbortSignal, opts?: Omit<RequestOptions, "signal">): Promise<T> {
  return request("GET", path, undefined, schema, { ...opts, signal });
}

/** The one way the browser changes anything. Sends the CSRF token and parses the answer. */
export function apiSend<T>(method: Exclude<Method, "GET">, path: string, body: unknown, schema: z.ZodType<T>, opts?: RequestOptions): Promise<T> {
  return request(method, path, body, schema, opts);
}

/** A file the server sent: its bytes and the name it suggested. */
export type Download = { blob: Blob; fileName: string };

/**
 * Fetches a file behind sign in (a download of a list). Like every call it asks for a fresh code when the server
 * wants one and then tries again. The browser saves the result with saveDownload. With a body it is sent as a change
 * (POST, with the CSRF token), for a file whose making is written down (barcode labels).
 */
export async function apiDownload(path: string, body?: unknown, retried = false): Promise<Download> {
  const headers: Record<string, string> = {};
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    if (csrfToken) headers["X-CSRF-Token"] = csrfToken;
  }
  let res: Response;
  try {
    res = await fetch(apiUrl(path), {
      method: body === undefined ? "GET" : "POST",
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: "include",
      signal: AbortSignal.timeout(20_000),
    });
  } catch {
    throw new ApiError(0, "UNREACHABLE", "Mission Control's server could not be reached.");
  }
  if (!res.ok) {
    const json: unknown = await res.json().catch(() => null);
    const parsed = apiErrorSchema.safeParse(json);
    if (!parsed.success) throw new ApiError(res.status, "UNKNOWN", "The server sent an unexpected answer.");
    const e = parsed.data.error;
    if (res.status === 401 && e.code === "UNAUTHENTICATED") onUnauthenticated();
    if (res.status === 403 && e.code === "STEP_UP_REQUIRED" && !retried && stepUpHandler) {
      if (await stepUpHandler()) return apiDownload(path, body, true);
    }
    const texts: Record<string, string> = {};
    for (const [name, value] of Object.entries(e.fields ?? {})) if (typeof value === "string") texts[name] = value;
    throw new ApiError(res.status, e.code, e.message, e.request_id, e.fields ? texts : undefined);
  }
  const named = /filename="?([^";]+)"?/i.exec(res.headers.get("Content-Disposition") ?? "")?.[1];
  return { blob: await res.blob(), fileName: named ?? "download" };
}

/** Hands a downloaded file to the browser to save. */
export function saveDownload({ blob, fileName }: Download) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = fileName;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** Plain words for any error, for showing to the team. */
export function errorMessage(e: unknown): string {
  return e instanceof ApiError ? e.message : "Something went wrong. Please try again.";
}
