/**
 * Headers on every Mission Control page. Only Mission Control itself may frame a page (the phone width check loads
 * it in a same origin frame), so no other site can lay it under a fake page and trick a click. Pages never send
 * their address to other sites in full, the browser never guesses a file's type, and the camera, microphone and
 * location stay off. HSTS keeps every visit on https once a browser has seen the site, so it is left off on a
 * local run (plain http). A script policy with nonces comes later (S14b); this policy only closes framing, the
 * base address, plugins and where forms may post.
 */
export function securityHeaders(dev: boolean): { key: string; value: string }[] {
  const headers = [
    { key: "X-Frame-Options", value: "SAMEORIGIN" },
    { key: "Content-Security-Policy", value: "frame-ancestors 'self'; base-uri 'self'; object-src 'none'; form-action 'self'" },
    { key: "X-Content-Type-Options", value: "nosniff" },
    { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
    { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
  ];
  if (!dev) headers.push({ key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" });
  return headers;
}
