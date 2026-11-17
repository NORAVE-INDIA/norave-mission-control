import { ApiError, errorMessage } from "@/lib/api/client";

import type { Errors, FieldName } from "./home-form";

/** Where a code belongs when the server sends no field name. */
const CODE_FIELD: Record<string, FieldName> = { CTA_INCOMPLETE: "ctaHref", BAD_LINK: "ctaHref", MEDIA_UNUSABLE: "hero" };

/** Names the server may use for a field, last part only: "home.cta.href" is "href". */
const NAME_FIELD: Record<string, FieldName> = { eyebrow: "eyebrow", headline: "headline", body: "body", label: "ctaLabel", href: "ctaHref", cta: "ctaHref", hero: "hero", asset_id: "hero", focus: "hero" };

/** Puts an API refusal on the right field. What has no field comes back as `rest`, to show above the buttons. */
export function mapSiteError(e: unknown): { errors: Errors; rest: string | null } {
  if (!(e instanceof ApiError)) return { errors: {}, rest: errorMessage(e) };
  const errors: Errors = {};
  for (const [name, message] of Object.entries(e.fields ?? {})) {
    // The footer's, the bar's, the menu's and the brand, contact, font, search, store mode and email refusals are kept by their full names in the editor, not put on a home field.
    if (name.startsWith("footer") || name.startsWith("announcement") || name === "nav" || name.startsWith("nav.") || name.startsWith("brand") || name.startsWith("contact") || name.startsWith("fonts") || name.startsWith("theme") || name.startsWith("seo") || name.startsWith("mode") || name.startsWith("redirects") || name.startsWith("emails")) continue;
    const field = NAME_FIELD[name.split(".").pop() ?? ""];
    if (field) errors[field] = message;
  }
  const byCode = CODE_FIELD[e.code];
  if (byCode && !errors[byCode]) errors[byCode] = e.message;
  return { errors, rest: Object.keys(errors).length ? null : e.message };
}
