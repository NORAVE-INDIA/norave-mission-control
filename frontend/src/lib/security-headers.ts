/**
 * Headers on every Mission Control page. Only Mission Control itself may frame a page (the phone width check loads
 * it in a same origin frame), so no other site can lay it under a fake page and trick a click. Pages never send
 * their address to other sites in full, the browser never guesses a file's type, and the camera, microphone and
 * location stay off. HSTS keeps every visit on https once a browser has seen the site, so it is left off on a
 * local run (plain http).
 *
 * The script policy (opening check 2, S14b): script files only from Mission Control and Cloudflare's robot check,
 * never any other site; the browser talks only to its API and the photo store (uploads go straight to it); frames
 * only Mission Control itself and the robot check. It does not stop an inline script: pages are prebuilt shells
 * (Cache Components) whose data Next writes as inline scripts, which a per request nonce cannot reach, so inline
 * scripts stay allowed and every typed text stays escaped. Photos may come from any https address (the media host
 * differs per environment; a photo cannot run code).
 */
export function securityHeaders(dev: boolean, apiURL?: string): { key: string; value: string }[] {
  const api = apiURL && apiURL !== "same-origin" ? originOf(apiURL) : "";
  const policy = [
    "default-src 'self'",
    ["script-src 'self' 'unsafe-inline'", dev && "'unsafe-eval'", "https://challenges.cloudflare.com"].filter(Boolean).join(" "),
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob: https:",
    "font-src 'self' data:",
    "media-src 'self' blob: https:",
    ["connect-src 'self'", api, "https://*.r2.cloudflarestorage.com", dev && "ws:"].filter(Boolean).join(" "),
    "frame-src 'self' https://challenges.cloudflare.com",
    "worker-src 'self' blob:",
    "frame-ancestors 'self'",
    "base-uri 'self'",
    "object-src 'none'",
    "form-action 'self'",
    !dev && "upgrade-insecure-requests",
  ].filter(Boolean);
  const headers = [
    { key: "X-Frame-Options", value: "SAMEORIGIN" },
    { key: "Content-Security-Policy", value: policy.join("; ") },
    { key: "X-Content-Type-Options", value: "nosniff" },
    { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
    { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
  ];
  if (!dev) headers.push({ key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" });
  return headers;
}

/** The scheme and host of an address, or "" when it cannot be read. */
function originOf(url: string): string {
  try {
    return new URL(url).origin;
  } catch {
    return "";
  }
}
