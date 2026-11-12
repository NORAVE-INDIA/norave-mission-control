/** What is being published: a product, a collection (both have an id) or the one site document. */
export type Target = { kind: "product"; id: string } | { kind: "collection"; id: string } | { kind: "site"; id?: undefined };

/** The address all calls for a target start with. The one place that knows the three paths. */
export function basePath(t: Target): string {
  if (t.kind === "site") return "/v1/site";
  return `/v1/${t.kind === "product" ? "products" : "collections"}/${encodeURIComponent(t.id)}`;
}

/** The word used in sentences. */
export const NOUN: Record<Target["kind"], string> = { product: "product", collection: "collection", site: "site content" };
