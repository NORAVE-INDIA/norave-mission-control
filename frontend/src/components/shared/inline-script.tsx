/**
 * Runs a small script while the HTML is parsed, before the first paint.
 * The type swap keeps React from warning about script tags on the client
 * (pattern from the Next.js guide "Preventing flash before hydration").
 */
export function InlineScript({ html }: { html: string }) {
  return (
    <script
      type={typeof window === "undefined" ? "text/javascript" : "text/plain"}
      suppressHydrationWarning
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
}
