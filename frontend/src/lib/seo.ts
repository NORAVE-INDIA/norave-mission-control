import { env } from "@/lib/env";

/** Where Google cuts the blue title and the grey description, near enough. */
export const TITLE_SHOWN = 60;
export const DESCRIPTION_SHOWN = 155;
/** The most the fields hold. */
export const SEO_TITLE_MAX = 70;
export const SEO_DESCRIPTION_MAX = 160;

/** Cuts text at a word edge when it is longer than `limit`, and adds "...". */
export function cutAt(text: string, limit: number): string {
  const clean = text.replace(/\s+/g, " ").trim();
  if (clean.length <= limit) return clean;
  const slice = clean.slice(0, limit - 3);
  const space = slice.lastIndexOf(" ");
  return `${(space > limit * 0.6 ? slice.slice(0, space) : slice).trimEnd()}...`;
}

export type SearchPreviewParts = {
  title: string;
  description: string;
  /** True when the title or description was empty, so the product's own name or text stands in. */
  titleFallback: boolean;
  descriptionFallback: boolean;
};

/** What a search result would show. Empty fields fall back to the name and the start of the description. */
export function searchPreview(input: { seoTitle: string; seoDescription: string; name: string; description: string }): SearchPreviewParts {
  const titleFallback = input.seoTitle.trim() === "";
  const descriptionFallback = input.seoDescription.trim() === "";
  return {
    title: cutAt(titleFallback ? input.name : input.seoTitle, TITLE_SHOWN),
    description: cutAt(descriptionFallback ? input.description : input.seoDescription, DESCRIPTION_SHOWN),
    titleFallback,
    descriptionFallback,
  };
}

/** The public store address from the settings, or null when it is not a web address. Never hardcoded here. */
export function storeBase(): string | null {
  try {
    const u = new URL(env.NEXT_PUBLIC_STORE_URL);
    return `${u.protocol}//${u.host}`;
  } catch {
    return null;
  }
}

/** The address as search results show it, "shop.example.com > products > slug". */
export function crumbs(base: string | null, section: "products" | "collections", slug: string): string {
  const host = base ? new URL(base).host : "your-store-address";
  return `${host} › ${section} › ${slug || "web-address"}`;
}

/** The full public link, or a placeholder form when the store address is not set. */
export function publicUrl(base: string | null, section: "products" | "collections", slug: string): string {
  return `${base ?? "https://your-store-address"}/${section}/${slug}`;
}
