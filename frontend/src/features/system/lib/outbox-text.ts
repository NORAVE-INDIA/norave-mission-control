/** Plain words for each event the store is told about. The one table to change a sentence. */
const EVENT_TEXT: Record<string, string> = {
  "product.published": "Product published",
  "product.unpublished": "Product taken off the store",
  "product.archived": "Product archived",
  "product.changed": "Product changed",
  "product.deleted": "Product deleted",
  "collection.published": "Collection published",
  "collection.unpublished": "Collection taken off the store",
  "collection.archived": "Collection archived",
  "collection.changed": "Collection changed",
  "price.changed": "Price changed",
  "site.published": "Site content published",
};

export function eventText(event: string): string {
  return EVENT_TEXT[event] ?? "Change";
}

/** "Not reachable yet" style reason from the status and the short reason the server kept. */
export function reasonText(status: number | null | undefined, error: string | null | undefined): string {
  if (error) return error;
  if (status) return `The store answered ${status}`;
  return "The store could not be reached";
}
