/** Pure helpers for the sign in address. Safe to use in the proxy and in the browser. */

/** Only addresses inside this site are safe to send people back to after signing in. */
export function safeNext(next: string | null | undefined): string {
  if (!next || !next.startsWith("/")) return "/";
  // Browsers drop tabs and newlines inside an address and read a backslash as a slash,
  // so "/\t/evil.com" would become "//evil.com". None of them are ever allowed.
  if (/[\u0000-\u001f\u007f-\u009f\s\\]/.test(next)) return "/";
  let url: URL;
  try {
    url = new URL(next, "http://x");
  } catch {
    return "/";
  }
  if (url.origin !== "http://x" || !url.pathname.startsWith("/") || url.pathname.startsWith("//")) return "/";
  // An encoded slash or backslash at the start is a trick for a later decode step.
  let decoded: string;
  try {
    decoded = decodeURIComponent(url.pathname);
  } catch {
    return "/";
  }
  if (decoded.startsWith("//") || decoded.includes("\\")) return "/";
  return url.pathname + url.search + url.hash;
}

export function loginUrl(next: string): string {
  const safe = safeNext(next);
  return safe === "/" ? "/login" : `/login?next=${encodeURIComponent(safe)}`;
}
