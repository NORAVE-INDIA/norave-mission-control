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
  "trending.changed": "Trending rail changed",
  "store.hourly": "Hourly clean up",
  "order.shipped": "On its way email",
  "order.delivered": "Delivered email",
  "order.tracking": "New tracking email",
  "order.address": "Address changed email",
  "order.new_date": "New dispatch date email",
};

/** What each change asks the store to do, shown when a row is opened. */
const EVENT_MEANING: Record<string, string> = {
  product: "Asks the store to show the product as it now is in Mission Control.",
  collection: "Asks the store to show the collection as it now is in Mission Control.",
  price: "Asks the store to show the new price.",
  site: "Asks the store to show the published site content: words, menus, brand and emails.",
  trending: "Asks the store to show the new trending rail.",
  store: "Asks the store to run its hourly clean up of old bags and sign in links.",
  order: "Asks the store to send the shopper the email for this order.",
};

export function eventText(event: string): string {
  return EVENT_TEXT[event] ?? "Change";
}

export function eventMeaning(event: string): string {
  return EVENT_MEANING[event.split(".")[0]] ?? "Asks the store to take a change made in Mission Control.";
}

/** "Not reachable yet" style reason from the status and the short reason the server kept. */
export function reasonText(status: number | null | undefined, error: string | null | undefined): string {
  if (error) return error;
  if (status) return `The store answered ${status}`;
  return "The store could not be reached";
}
