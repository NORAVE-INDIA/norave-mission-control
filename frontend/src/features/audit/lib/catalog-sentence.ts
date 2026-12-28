import { formatDay, formatStamp } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { monthLabel } from "@/lib/month";

import { HIDE_REASONS } from "@/features/reviews/api/schemas";

import type { AuditItem } from "../api/schemas";

/** The catalog actions the audit log knows, with plain names for the filter. */
export const CATALOG_ACTION_OPTIONS: { value: string; label: string }[] = [
  { value: "product.created", label: "Product created" },
  { value: "product.updated", label: "Product changed" },
  { value: "product.images_updated", label: "Product images changed" },
  { value: "product.lookbook_updated", label: "Product lookbook changed" },
  { value: "product.deleted", label: "Product deleted" },
  { value: "product.restored", label: "Product restored" },
  { value: "product.duplicated", label: "Product duplicated" },
  { value: "variant.generated", label: "Variants created" },
  { value: "variant.updated", label: "Variant changed" },
  { value: "variant.order_updated", label: "Variants reordered" },
  { value: "price.set", label: "Price set" },
  { value: "price.sale_ended", label: "Sale ended" },
  { value: "price.cancelled", label: "Scheduled price cancelled" },
  { value: "stock.adjusted", label: "Stock adjusted" },
  { value: "barcode.given", label: "Barcode given" },
  { value: "barcode.replaced", label: "Barcode replaced" },
  { value: "barcode.retired", label: "Barcode retired" },
  { value: "labels.printed", label: "Labels printed" },
  { value: "batch.created", label: "Batch planned" },
  { value: "batch.updated", label: "Batch changed" },
  { value: "batch.opened", label: "Batch opened" },
  { value: "batch.closed", label: "Batch closed" },
  { value: "batch.went_ahead", label: "Batch went ahead" },
  { value: "batch.extended", label: "Batch given a new date" },
  { value: "batch.called_off", label: "Batch called off" },
  { value: "batch.arrived", label: "Batch arrived" },
  { value: "batch.dispatched", label: "Batch dispatched" },
  { value: "collection.created", label: "Collection created" },
  { value: "collection.updated", label: "Collection changed" },
  { value: "collection.deleted", label: "Collection deleted" },
  { value: "collection.restored", label: "Collection restored" },
  { value: "collection.reordered", label: "Collections reordered" },
  { value: "collection.products_updated", label: "Collection products changed" },
  { value: "product.published", label: "Product published" },
  { value: "product.unpublished", label: "Product unpublished" },
  { value: "product.archived", label: "Product archived" },
  { value: "product.unarchived", label: "Product unarchived" },
  { value: "product.changes_discarded", label: "Product changes discarded" },
  { value: "collection.published", label: "Collection published" },
  { value: "collection.unpublished", label: "Collection unpublished" },
  { value: "collection.archived", label: "Collection archived" },
  { value: "collection.unarchived", label: "Collection unarchived" },
  { value: "collection.changes_discarded", label: "Collection changes discarded" },
  { value: "site.draft_saved", label: "Site content draft saved" },
  { value: "site.draft_discarded", label: "Site content draft discarded" },
  { value: "site.published", label: "Site content published" },
  { value: "site.restored", label: "Site content restored" },
  { value: "site.preview_link_created", label: "Site preview link made" },
  { value: "site.email_test_sent", label: "Customer email test sent" },
  { value: "price.applied", label: "Price applied on the store" },
  { value: "outbox.retried", label: "Store update retried" },
  { value: "outbox.dismissed", label: "Store update dismissed" },
  { value: "amazon.checked", label: "Amazon check" },
  { value: "variant.amazon_sku_set", label: "Amazon SKU changed" },
  { value: "leads.saved", label: "Leads added" },
  { value: "lead.updated", label: "Lead changed" },
  { value: "lead.deleted", label: "Lead deleted" },
  { value: "leads.exported", label: "Leads downloaded" },
  { value: "expenses.exported", label: "Expenses downloaded" },
  { value: "pnl.exported", label: "Profit and loss downloaded" },
  { value: "eway.limits_saved", label: "E-way bill limits changed" },
  { value: "order.eway_set", label: "E-way bill number kept" },
  { value: "cost.set", label: "Purchase cost set" },
  { value: "expense.credit", label: "Input credit marked" },
  { value: "board_card.added", label: "Board card added" },
  { value: "board_card.changed", label: "Board card changed" },
  { value: "board_card.moved", label: "Board card moved" },
  { value: "board_card.removed", label: "Board card removed" },
  { value: "vendor_licence.added", label: "BIS licence added" },
  { value: "vendor_licence.changed", label: "BIS licence changed" },
  { value: "vendor_licence.removed", label: "BIS licence removed" },
  { value: "purchase_order.added", label: "Purchase order made" },
  { value: "purchase_order.changed", label: "Purchase order changed" },
  { value: "purchase_order.ordered", label: "Purchase order sent" },
  { value: "purchase_order.cancelled", label: "Purchase order cancelled" },
  { value: "review.approved", label: "Review approved" },
  { value: "review.hidden", label: "Review hidden" },
  { value: "review.replied", label: "Review answered" },
  { value: "purchase_order.received", label: "Purchase order pieces received" },
  { value: "purchase_order.closed_short", label: "Purchase order closed short" },
  { value: "recurring.added", label: "Recurring cost added" },
  { value: "recurring.changed", label: "Recurring cost changed" },
  { value: "recurring.paused", label: "Recurring cost paused" },
  { value: "recurring.resumed", label: "Recurring cost resumed" },
  { value: "recurring.ended", label: "Recurring cost ended" },
  { value: "size_chart.created", label: "Size chart added" },
  { value: "size_chart.updated", label: "Size chart changed" },
  { value: "size_chart.deleted", label: "Size chart deleted" },
  { value: "share_link.created", label: "Share link made" },
  { value: "share_link.saved", label: "Share link changed" },
  { value: "share_link.switched", label: "Share link switched on or off" },
  { value: "campaign.created", label: "Campaign made" },
  { value: "campaign.updated", label: "Campaign changed" },
  { value: "campaign.deleted", label: "Campaign deleted" },
  { value: "campaign.prompt_written", label: "Campaign photo prompt written" },
  { value: "campaign.prompt_edited", label: "Campaign photo prompt changed" },
  { value: "campaign.people_added", label: "People added to a campaign" },
  { value: "campaign.people_removed", label: "People taken off a campaign" },
  { value: "campaign.people_exported", label: "Campaign people downloaded" },
  { value: "campaign.email_saved", label: "Campaign email saved" },
  { value: "campaign.email_deleted", label: "Campaign email deleted" },
  { value: "campaign.email_test_sent", label: "Campaign email test sent" },
  { value: "campaign.email_scheduled", label: "Campaign email sent or set for later" },
  { value: "campaign.email_called_back", label: "Campaign email called back" },
  { value: "campaign.email_stopped", label: "Campaign email stopped" },
  { value: "campaign.calendar_link_made", label: "Campaign calendar link made" },
  { value: "campaign.calendar_link_removed", label: "Campaign calendar link turned off" },
  { value: "campaign.journey_switched", label: "Journey switched on or off" },
  { value: "campaign.journey_saved", label: "Journey email or wait changed" },
  { value: "look.created", label: "Look added" },
  { value: "look.updated", label: "Look changed" },
  { value: "look.reordered", label: "Looks reordered" },
  { value: "look.pins_updated", label: "Look pins changed" },
  { value: "look.shots_updated", label: "Look closer photos changed" },
  { value: "look.deleted", label: "Look deleted" },
  { value: "trending.starred", label: "Starred for trending" },
  { value: "trending.unstarred", label: "Unstarred from trending" },
  { value: "trending.reordered", label: "Trending rail reordered" },
  { value: "trending.rail_saved", label: "Trending rail settings saved" },
  { value: "trending.pictures_saved", label: "Clothing rail pictures saved" },
  { value: "clothing_rail.added", label: "Added to the clothing rail" },
  { value: "clothing_rail.removed", label: "Taken off the clothing rail" },
  { value: "clothing_rail.reordered", label: "Clothing rail reordered" },
  { value: "clothing_rail.model_saved", label: "Clothing rail 3D model saved" },
  { value: "clothing_rail.show_changed", label: "Clothing rail pictures or 3D model chosen" },
  { value: "seller.saved", label: "Seller details saved" },
  { value: "seller.signature_added", label: "Invoice signature added" },
  { value: "delivery.saved", label: "Delivery settings saved" },
  { value: "invoice.draft_saved", label: "Invoice draft saved" },
  { value: "invoice.issued", label: "Invoice issued" },
  { value: "invoice.cancelled", label: "Invoice cancelled" },
  { value: "invoice.discarded", label: "Invoice draft discarded" },
  { value: "invoice.downloaded", label: "Invoice PDF downloaded" },
  { value: "invoice.emailed", label: "Invoice emailed" },
  { value: "people.removed", label: "Person removed" },
  { value: "people.merged", label: "People merged" },
  { value: "people.list_exported", label: "List downloaded" },
  { value: "people.list_told", label: "List marked as told" },
  { value: "people.revealed", label: "Contact opened" },
  { value: "subbrand.created", label: "Sub brand created" },
  { value: "subbrand.updated", label: "Sub brand changed" },
  { value: "subbrand.deleted", label: "Sub brand deleted" },
];

function field(value: unknown, key: string): unknown {
  return value && typeof value === "object" ? (value as Record<string, unknown>)[key] : undefined;
}

function text(value: unknown): string | null {
  return typeof value === "string" && value.trim() ? value.trim() : null;
}

/** ", version 3" when the entry recorded a version. */
function versionText(item: AuditItem): string {
  const v = num(item, "version");
  return v === null ? "" : `, version ${v}`;
}

/** The first of these keys that holds text, looking at what was recorded after the change, then before. */
function pick(item: AuditItem, keys: string[], fallback: string): string {
  for (const side of [item.after, item.before]) for (const k of keys) {
    const t = text(field(side, k));
    if (t) return t;
  }
  return fallback;
}

function num(item: AuditItem, key: string): number | null {
  for (const side of [item.after, item.before]) {
    const v = field(side, key);
    if (typeof v === "number" && Number.isFinite(v)) return v;
  }
  return null;
}

/** The SKUs an entry is about: a list, one SKU, or "some variants". */
function skus(item: AuditItem): string {
  for (const side of [item.after, item.before]) {
    const list = field(side, "skus") ?? field(side, "variants");
    if (Array.isArray(list)) {
      const names = list.filter((s): s is string => typeof s === "string");
      if (names.length === 1) return names[0];
      if (names.length > 1) return `${names.length} variants of ${pick(item, ["product", "product_name", "name"], "a product")}`;
    }
    const one = text(field(side, "sku"));
    if (one) return one;
  }
  return "a variant";
}

const product = (i: AuditItem) => pick(i, ["name", "product", "product_name"], "a product");
const SIDE_OF = { men: "the men's", women: "the women's", both: "both sides'" } as const;
/** Entries from before the women's side carry no side, and were always the men's rail. */
const railOf = (i: AuditItem) => (pick(i, ["side"], "") === "women" ? "the women's rail" : "the trending rail");
/** "the look Summer ride", or just "a look" when it has no title. */
const lookName = (i: AuditItem) => {
  const title = pick(i, ["title"], "");
  return title ? `the look ${title}` : "a look";
};
const collection = (i: AuditItem) => pick(i, ["name", "collection"], "a collection");
/** "the product Name", or just "a product" when the entry has no name, never "the product a product". */
const named = (noun: string, label: string) => (label === `a ${noun}` ? label : `the ${noun} ${label}`);

/**
 * One plain sentence for a catalog audit entry, without the person (that has its own column),
 * for example "Changed the price of NRV-HAT-M-TAN to ₹1,499". null for any other action.
 */
export function describeCatalogAudit(item: AuditItem): string | null {
  switch (item.action) {
    case "product.created":
      return `Created ${named("product", product(item))}`;
    case "product.updated":
      return `Changed ${named("product", product(item))}`;
    case "product.images_updated":
      return `Changed the images of ${product(item)}`;
    case "product.lookbook_updated": {
      const on = (item.after as { enabled?: unknown } | null)?.enabled === true;
      const looks = num(item, "looks");
      const count = looks === null ? "" : `, ${looks} ${looks === 1 ? "look" : "looks"}`;
      return `Lookbook ${on ? "on" : "off"} for ${product(item)}${count}`;
    }
    case "product.deleted":
      return `Moved ${named("product", product(item))} to the trash`;
    case "product.restored":
      return `Restored ${named("product", product(item))}`;
    case "product.duplicated":
      return `Made a copy of ${product(item)}`;
    case "variant.generated":
      return `Created variants for ${product(item)}`;
    case "variant.updated":
      return `Changed the variant ${skus(item)}`;
    case "variant.order_updated":
      return `Changed the order of the variants of ${product(item)}`;
    case "price.set": {
      const price = num(item, "price_paise");
      const sale = pick(item, ["kind"], "regular") === "sale";
      const to = price === null ? "" : ` to ${formatPaise(price)}`;
      return sale ? `Started a sale on ${skus(item)}${to}` : `Changed the price of ${skus(item)}${to}`;
    }
    case "price.sale_ended":
      return `Ended the sale on ${skus(item)}`;
    case "price.cancelled":
      return `Cancelled a scheduled price for ${skus(item)}`;
    case "stock.adjusted": {
      const delta = num(item, "delta");
      const after = num(item, "stock_on_hand") ?? num(item, "stock");
      if (delta === null) return `Adjusted the stock of ${skus(item)}`;
      const verb = delta > 0 ? `Added ${delta} to` : delta < 0 ? `Removed ${Math.abs(delta)} from` : "Checked";
      return `${verb} the stock of ${skus(item)}${after === null ? "" : `, now ${after}`}`;
    }
    case "collection.created":
      return `Created ${named("collection", collection(item))}`;
    case "collection.updated":
      return `Changed ${named("collection", collection(item))}`;
    case "collection.deleted":
      return `Moved ${named("collection", collection(item))} to the trash`;
    case "collection.restored":
      return `Restored ${named("collection", collection(item))}`;
    case "collection.reordered":
      return "Changed the order of the collections";
    case "collection.products_updated":
      return `Changed the products in ${collection(item)}`;
    case "product.published":
      return `Published ${product(item)}${versionText(item)}`;
    case "product.unpublished":
      return `Took ${product(item)} off the store`;
    case "product.archived":
      return `Archived ${named("product", product(item))}`;
    case "product.unarchived":
      return `Unarchived ${named("product", product(item))}`;
    case "product.changes_discarded":
      return `Discarded the unpublished changes to ${product(item)}`;
    case "collection.published":
      return `Published ${collection(item)}${versionText(item)}`;
    case "collection.unpublished":
      return `Took ${collection(item)} off the store`;
    case "collection.archived":
      return `Archived ${named("collection", collection(item))}`;
    case "collection.unarchived":
      return `Unarchived ${named("collection", collection(item))}`;
    case "collection.changes_discarded":
      return `Discarded the unpublished changes to ${collection(item)}`;
    case "site.draft_saved":
      return "Saved a draft of the site content";
    case "site.draft_discarded":
      return "Discarded the draft of the site content";
    case "site.published":
      return `Published the site content${versionText(item)}`;
    case "site.restored":
      return "Restored an older version of the site content into a draft";
    case "site.preview_link_created":
      return "Made a preview link for the site draft";
    case "site.email_test_sent":
      return "Sent a test of a customer email to their own address";
    case "price.applied":
      return `The store took the new price of ${skus(item)}`;
    case "outbox.retried":
      return "Sent a store update again";
    case "outbox.dismissed": {
      const n = (item.after as { rows?: number } | null)?.rows ?? 1;
      return n === 1 ? "Dismissed a store update that gave up" : `Dismissed ${n} store updates that gave up`;
    }
    case "amazon.checked": {
      const a = item.after as { source?: string; status?: string; products?: number; differing?: number } | null;
      const from = a?.source === "api" ? "by reading Amazon" : "from an uploaded report";
      if (a?.status === "failed") return `Tried to compare the store with Amazon ${from}, but Amazon did not answer`;
      return `Compared the store with Amazon ${from}: ${a?.differing ?? 0} of ${a?.products ?? 0} products need a look`;
    }
    case "leads.saved": {
      const a = item.after as { saved?: number; source?: string } | null;
      const n = a?.saved ?? 0;
      return `Added ${n} ${n === 1 ? "lead" : "leads"} ${a?.source === "csv" ? "from a CSV" : "from Google"}`;
    }
    case "lead.updated": {
      const a = item.after as { name?: string; status?: string } | null;
      return `Changed the lead ${a?.name ?? ""}`.trim();
    }
    case "lead.deleted": {
      const b = item.before as { name?: string } | null;
      return `Deleted the lead ${b?.name ?? ""}`.trim();
    }
    case "leads.exported": {
      const n = (item.after as { leads?: number } | null)?.leads ?? 0;
      return `Downloaded ${n} ${n === 1 ? "lead" : "leads"}`;
    }
    case "pnl.exported": {
      const a = item.after as { year?: number; format?: string } | null;
      const as = { pdf: " as a PDF", md: " as Markdown", csv: " as a spreadsheet" }[a?.format ?? "csv"] ?? "";
      return a?.year ? `Downloaded the profit and loss of April ${a.year} to March ${a.year + 1}${as}` : `Downloaded the profit and loss${as}`;
    }
    case "eway.limits_saved": {
      const a = item.after as { between_paise?: number; within_paise?: number } | null;
      return typeof a?.between_paise === "number" && typeof a?.within_paise === "number"
        ? `Set the e-way bill limits to ${formatPaise(a.between_paise)} between states and ${formatPaise(a.within_paise)} within the home state`
        : "Changed the e-way bill limits";
    }
    case "order.eway_set": {
      const n = (item.after as { number?: string } | null)?.number;
      return n ? `Kept the e-way bill number ${n}` : "Kept an e-way bill number";
    }
    case "expenses.exported": {
      const a = item.after as { month?: string; expenses?: number; format?: string } | null;
      const n = a?.expenses ?? 0;
      const as = { pdf: " as a PDF", md: " as Markdown", csv: " as a spreadsheet" }[a?.format ?? "csv"] ?? "";
      return `Downloaded ${n} ${n === 1 ? "expense" : "expenses"} of ${a?.month ? monthLabel(a.month) : "a month"}${as}`;
    }
    case "cost.set": {
      const a = item.after as { sizes?: string[]; cost_paise?: number; vendor?: string } | null;
      const n = a?.sizes?.length ?? 0;
      const sizes = n === 1 ? a?.sizes?.[0] : `${n} sizes`;
      return `Set the purchase cost of ${sizes ?? "a size"}${typeof a?.cost_paise === "number" ? ` to ${formatPaise(a.cost_paise)}` : ""}${a?.vendor ? ` from ${a.vendor}` : ""}`;
    }
    case "purchase_order.received": {
      const a = item.after as { po?: string; received?: string[]; all_in?: boolean } | null;
      return `Received ${a?.received?.join(", ") ?? "pieces"} on ${a?.po ?? "a purchase order"}${a?.all_in ? ", every piece now in" : ""}`;
    }
    case "purchase_order.closed_short": {
      const a = item.after as { po?: string; reason?: string } | null;
      return `Closed ${a?.po ?? "a purchase order"} short${a?.reason ? `: ${a.reason}` : ""}`;
    }
    case "purchase_order.added":
    case "purchase_order.changed":
    case "purchase_order.ordered":
    case "purchase_order.cancelled": {
      const a = item.after as { po?: string; vendor?: string; pieces?: number; reason?: string; without_bis?: boolean } | null;
      const verb = { "purchase_order.added": "Made", "purchase_order.changed": "Changed", "purchase_order.ordered": "Ordered", "purchase_order.cancelled": "Cancelled" }[item.action];
      const what = `${verb} ${a?.po ?? "a purchase order"}${a?.vendor ? ` to ${a.vendor}` : ""}${typeof a?.pieces === "number" ? `, ${a.pieces} pieces` : ""}`;
      if (a?.without_bis) return `${what}, with no BIS licence in force`;
      return item.action === "purchase_order.cancelled" && a?.reason ? `${what}: ${a.reason}` : what;
    }
    case "board_card.added":
    case "board_card.changed":
    case "board_card.removed": {
      const a = (item.action === "board_card.removed" ? item.before : item.after) as { title?: string; for?: string } | null;
      const verb = { "board_card.added": "Added", "board_card.changed": "Changed", "board_card.removed": "Removed" }[item.action];
      return `${verb} the board card "${a?.title ?? ""}"${a?.for ? ` for ${a.for}` : ""}`;
    }
    case "board_card.moved": {
      const b = item.before as { lane?: string } | null;
      const a = item.after as { title?: string; lane?: string } | null;
      const words: Record<string, string> = { todo: "To do", doing: "Doing", done: "Done" };
      return `Moved the board card "${a?.title ?? ""}" from ${words[b?.lane ?? ""] ?? "a column"} to ${words[a?.lane ?? ""] ?? "another"}`;
    }
    case "vendor_licence.added":
    case "vendor_licence.changed":
    case "vendor_licence.removed": {
      const a = item.after as { vendor?: string; number?: string; valid_until?: string } | null;
      const verb = { "vendor_licence.added": "Added", "vendor_licence.changed": "Changed", "vendor_licence.removed": "Removed" }[item.action];
      return `${verb} BIS licence ${a?.number ?? ""} of ${a?.vendor ?? "a vendor"}${item.action !== "vendor_licence.removed" && a?.valid_until ? `, in force until ${formatDay(a.valid_until)}` : ""}`;
    }
    case "expense.credit": {
      const b = item.before as { credit?: string } | null;
      const a = item.after as { credit?: string; expense?: string } | null;
      return `Changed the input credit on ${a?.expense ?? "an expense"}${b?.credit ? ` from ${b.credit}` : ""} to ${a?.credit ?? "its own state"}`;
    }
    case "recurring.added":
    case "recurring.changed":
    case "recurring.paused":
    case "recurring.resumed":
    case "recurring.ended": {
      const a = item.after as { vendor?: string; total_paise?: number } | null;
      const verb = { "recurring.added": "Added", "recurring.changed": "Changed", "recurring.paused": "Paused", "recurring.resumed": "Resumed", "recurring.ended": "Ended" }[item.action];
      return `${verb} the recurring cost to ${a?.vendor ?? "a vendor"}${typeof a?.total_paise === "number" ? `, ${formatPaise(a.total_paise)} a month` : ""}`;
    }
    case "share_link.created":
      return `Made the share link ${shareName(item)}`;
    case "share_link.saved":
      return `Changed the share link ${shareName(item)}`;
    case "share_link.switched": {
      const a = item.after as { active?: boolean } | null;
      return `${a?.active ? "Switched on" : "Switched off"} the share link ${shareName(item)}`;
    }
    case "campaign.created":
      return `Made the campaign ${campaignName(item)}`;
    case "campaign.updated":
      return `Changed the campaign ${campaignName(item)}`;
    case "campaign.deleted":
      return `Deleted the campaign ${campaignName(item)}`;
    case "campaign.prompt_written":
      return `Wrote the photo prompt of ${campaignName(item)} with the Campaign image bot`;
    case "campaign.prompt_edited":
      return `Changed the photo prompt of ${campaignName(item)}`;
    case "campaign.people_added": {
      const a = item.after as { added?: number; list?: string } | null;
      return `Added ${peopleCount(a?.added)} to the campaign ${campaignName(item)}${a?.list ? ` from ${a.list}` : ""}`;
    }
    case "campaign.people_removed": {
      const b = item.before as { removed?: number; list?: string } | null;
      return b?.list
        ? `Took ${peopleCount(b.removed)} from ${b.list} off the campaign ${campaignName(item)}`
        : `Took ${peopleCount(b?.removed)} off the campaign ${campaignName(item)}`;
    }
    case "campaign.people_exported": {
      const a = item.after as { people?: number } | null;
      return `Downloaded ${peopleCount(a?.people)} of the campaign ${campaignName(item)}`;
    }
    case "campaign.email_saved":
      return `Saved the email ${emailSubject(item)} of ${campaignName(item)}`;
    case "campaign.email_deleted":
      return `Deleted the email ${emailSubject(item)} of ${campaignName(item)}`;
    case "campaign.email_test_sent": {
      const a = item.after as { to?: string } | null;
      return `Sent a test of the email ${emailSubject(item)} of ${campaignName(item)}${a?.to ? ` to ${a.to}` : ""}`;
    }
    case "campaign.email_scheduled": {
      const a = item.after as { now?: boolean; send_at?: string; people?: number } | null;
      return a?.now
        ? `Sent the email ${emailSubject(item)} of ${campaignName(item)} to ${peopleCount(a.people)}`
        : `Set the email ${emailSubject(item)} of ${campaignName(item)} to go ${a?.send_at ? `on ${formatStamp(a.send_at)}` : "later"}`;
    }
    case "campaign.email_called_back":
      return `Called back the email ${emailSubject(item)} of ${campaignName(item)}`;
    case "campaign.email_stopped":
      return `Stopped sending the email ${emailSubject(item)} of ${campaignName(item)}`;
    case "campaign.calendar_link_made":
      return (item.before as { on?: boolean } | null)?.on ? "Made a new campaign calendar link, the old one stopped" : "Made a campaign calendar link for their own calendar";
    case "campaign.calendar_link_removed":
      return "Turned off their campaign calendar link";
    case "campaign.journey_switched":
      return `${(item.after as { on?: boolean } | null)?.on ? "Switched on" : "Switched off"} the journey ${campaignName(item)}`;
    case "campaign.journey_saved": {
      const b = item.before as { wait_hours?: number; subject?: string; body?: string; button_label?: string } | null;
      const a = item.after as { wait_hours?: number; subject?: string; body?: string; button_label?: string } | null;
      const wordsChanged = a?.subject !== b?.subject || a?.body !== b?.body || a?.button_label !== b?.button_label;
      const waitChanged = a?.wait_hours !== b?.wait_hours;
      if (waitChanged && !wordsChanged) return `Changed how long the journey ${campaignName(item)} waits`;
      return `Changed the email of the journey ${campaignName(item)}${waitChanged ? " and how long it waits" : ""}`;
    }
    case "size_chart.created":
      return `Added the size chart ${chartName(item)}`;
    case "size_chart.updated":
      return `Changed the size chart ${chartName(item)}`;
    case "size_chart.deleted":
      return `Deleted the size chart ${chartName(item)}`;
    case "look.created":
      return `Added ${lookName(item)}`;
    case "look.updated": {
      type Was = { visible?: boolean; side?: keyof typeof SIDE_OF; line?: string; focus_x?: number; focus_y?: number };
      const b = item.before as Was | null;
      const a = item.after as Was | null;
      if (a?.visible !== undefined && a.visible !== b?.visible) return `${a.visible ? "Showed" : "Hid"} ${lookName(item)} on the store`;
      if (a?.side && a.side !== b?.side) return `Put ${lookName(item)} in ${SIDE_OF[a.side]} Lookbook`;
      if (a?.line !== b?.line) return `Changed the line under ${lookName(item)}`;
      if (a?.focus_x !== b?.focus_x || a?.focus_y !== b?.focus_y) return `Changed the part of ${lookName(item)} a phone shows`;
      return `Changed the title of ${lookName(item)}`;
    }
    case "look.reordered":
      return "Changed the order of the looks";
    case "look.pins_updated": {
      const n = num(item, "products");
      return `Changed the products tagged in ${lookName(item)}${n === null ? "" : `, now ${n}`}`;
    }
    case "look.shots_updated": {
      const n = num(item, "photos");
      return `Changed the closer photos of ${lookName(item)}${n === null ? "" : `, now ${n}`}`;
    }
    case "look.deleted":
      return `Deleted ${lookName(item)}`;
    case "trending.starred":
      return `Starred ${product(item)} for ${railOf(item)}`;
    case "trending.unstarred":
      return `Took ${product(item)} off ${railOf(item)}`;
    case "trending.reordered":
      return `Changed the order of ${railOf(item)}`;
    case "trending.rail_saved": {
      const a = item.after as { enabled?: boolean; style?: string } | null;
      const style = a?.style === "clothing" ? " as the clothing rail" : a?.style === "hanging" ? " as the hanging rail" : "";
      const page = railOf(item) === "the women's rail" ? "the women's front page" : "the home page";
      return a?.enabled ? `Saved ${railOf(item)}, showing on ${page}${style}` : `Saved ${railOf(item)}, hidden from ${page}`;
    }
    case "clothing_rail.added":
      return `Hung ${pick(item, ["name"], "a product")} on the clothing rail`;
    case "clothing_rail.removed":
      return `Took ${pick(item, ["name"], "a product")} off the clothing rail`;
    case "clothing_rail.reordered":
      return "Reordered the clothing rail";
    case "clothing_rail.show_changed": {
      const a = item.after as { name?: string; show?: string } | null;
      return `${a?.name ?? "A product"} now shows its ${a?.show === "model" ? "3D model" : "pictures"} on the clothing rail`;
    }
    case "clothing_rail.model_saved": {
      const a = item.after as { name?: string; model?: string } | null;
      const name = a?.name ?? "a product";
      return a?.model ? `Gave ${name} a 3D model on the clothing rail` : `Took away the 3D model of ${name} on the clothing rail`;
    }
    case "trending.pictures_saved": {
      const a = item.after as { name?: string; front?: boolean } | null;
      return a?.front ? `Saved the clothing rail pictures of ${a?.name ?? "a product"}` : `Took away the clothing rail pictures of ${a?.name ?? "a product"}`;
    }
    case "seller.saved": {
      const a = item.after as { version?: number; gstin?: string } | null;
      return `Saved the seller details for invoices, version ${a?.version ?? ""}`.trim();
    }
    case "delivery.saved": {
      const a = item.after as { version?: number; ready_min_days?: number; ready_max_days?: number; road_days?: number; courier_min_days?: number; courier_max_days?: number } | null;
      const courier = a?.courier_min_days ? `, the courier ${a.courier_min_days} to ${a.courier_max_days} more` : "";
      const road = a?.road_days ? `, long on the road after ${a.road_days} days` : "";
      return `Saved the delivery settings, version ${a?.version ?? ""}, ${a?.ready_min_days ?? ""} to ${a?.ready_max_days ?? ""} working days${courier}${road}`;
    }
    case "seller.signature_added": {
      const a = item.after as { method?: string } | null;
      const how = a?.method === "typed" ? "typed" : a?.method === "uploaded" ? "uploaded" : "drawn";
      return `Added a signature for invoices, ${how}`;
    }
    case "invoice.draft_saved": {
      const a = item.after as { name?: string; created?: boolean } | null;
      const what = (a?.name ?? "Draft invoice").replace(/^Draft invoice/, "a draft invoice");
      return a?.created ? `Started ${what}` : `Saved ${what}`;
    }
    case "invoice.issued": {
      const a = item.after as { name?: string; total?: number; buyer?: string } | null;
      const to = a?.buyer ? ` to ${a.buyer}` : "";
      return `Issued invoice ${a?.name ?? ""}${to}${typeof a?.total === "number" ? ` for ${formatPaise(a.total)}` : ""}`;
    }
    case "invoice.cancelled": {
      const a = item.after as { name?: string; reason?: string } | null;
      return `Cancelled invoice ${a?.name ?? ""}${a?.reason ? `: ${a.reason}` : ""}`;
    }
    case "invoice.discarded":
      return "Discarded a draft invoice";
    case "invoice.downloaded": {
      const a = item.after as { name?: string; opened?: boolean } | null;
      return `${a?.opened ? "Opened" : "Downloaded"} the PDF of invoice ${a?.name ?? ""}`.trim();
    }
    case "invoice.emailed": {
      const a = item.after as { name?: string; to?: string } | null;
      return `Emailed invoice ${a?.name ?? ""}${a?.to ? ` to ${a.to}` : ""}`;
    }
    case "people.removed": {
      const a = item.after as { lists?: number; list_names?: string[] } | null;
      const names = a?.list_names?.length ? ` (${a.list_names.join(", ")})` : "";
      return `Removed a person who was on ${a?.lists ?? 0} ${a?.lists === 1 ? "list" : "lists"}${names}`;
    }
    case "people.merged": {
      const a = item.after as { lists_moved?: number; lists_joined?: number; choices?: number; phone_moved?: boolean } | null;
      const lists = (a?.lists_moved ?? 0) + (a?.lists_joined ?? 0);
      return `Merged a record without an account into an account, with ${lists} ${lists === 1 ? "list" : "lists"} and ${a?.choices ?? 0} ${a?.choices === 1 ? "choice" : "choices"}${a?.phone_moved ? " and the number" : ""}`;
    }
    case "people.list_exported": {
      const a = item.after as { list?: string; people?: number } | null;
      return `Downloaded the ${a?.list ?? "a"} list, ${a?.people ?? 0} ${a?.people === 1 ? "person" : "people"}`;
    }
    case "people.revealed":
      return "Opened a person's full mobile number and email";
    case "people.list_told": {
      const a = item.after as { list?: string; people?: number } | null;
      return `Marked the ${a?.list ?? "a"} list as told, ${a?.people ?? 0} ${a?.people === 1 ? "person" : "people"}`;
    }
    case "barcode.given": {
      const a = item.after as { name?: string; size?: string; barcode?: string; kind?: string } | null;
      const kind = a?.kind === "inhouse" ? "an in-house barcode" : "the barcode";
      return `Gave ${a?.name ?? "a product"}, ${a?.size ?? "a size"} ${kind} ${a?.barcode ?? ""}`.trim();
    }
    case "barcode.replaced":
    case "barcode.retired": {
      const a = item.after as { name?: string; size?: string; barcode?: string; reason?: string } | null;
      const b = item.before as { barcode?: string } | null;
      const what = `${a?.name ?? "a product"}, ${a?.size ?? "a size"}`;
      const why = a?.reason ? `. Reason: ${a.reason}` : "";
      return item.action === "barcode.retired"
        ? `Retired the barcode ${b?.barcode ?? ""} of ${what}${why}`
        : `Replaced the barcode of ${what}, ${b?.barcode ?? ""} with ${a?.barcode ?? ""}${why}`;
    }
    case "labels.printed": {
      const a = item.after as { name?: string; size?: string; copies?: number; sheet?: string } | null;
      const n = a?.copies ?? 0;
      const on = a?.sheet === "roll" ? "on the label printer" : "on A4 sticker sheets";
      return `Printed ${n} barcode ${n === 1 ? "label" : "labels"} for ${a?.name ?? "a product"}, ${a?.size ?? "a size"} ${on}`;
    }
    case "variant.amazon_sku_set": {
      const a = item.after as { name?: string; sku?: string; amazon_sku?: string | null } | null;
      const what = `${a?.name ?? "a product"} (${a?.sku ?? "a size"})`;
      return a?.amazon_sku ? `Set the Amazon SKU of ${what} to ${a.amazon_sku}` : `Set ${what} to use its own SKU on Amazon`;
    }
    case "subbrand.created":
      return `Added ${named("sub brand", pick(item, ["name"], "a sub brand"))}`;
    case "subbrand.updated":
      return `Changed ${named("sub brand", pick(item, ["name"], "a sub brand"))}`;
    case "subbrand.deleted":
      return `Deleted ${named("sub brand", pick(item, ["name"], "a sub brand"))}`;
    case "review.approved":
      return `Approved the review of ${pick(item, ["piece"], "a piece")}${field(item.after, "photos_shown") === false ? ", without its photos" : ""}`;
    case "review.hidden":
      return `Hid the review of ${pick(item, ["piece"], "a piece")}: ${HIDE_REASONS.find((h) => h.value === field(item.after, "hide_reason"))?.label.toLowerCase() ?? "a review rule"}`;
    case "review.replied":
      return text(field(item.after, "reply"))
        ? `Replied to the review of ${pick(item, ["piece"], "a piece")}`
        : `Removed the reply to the review of ${pick(item, ["piece"], "a piece")}`;
    default:
      return null;
  }
}

/** A share link's name from what the audit row kept (Phase 17a); its key is never kept. */
function shareName(item: AuditItem): string {
  const a = item.after as { name?: string } | null;
  const b = item.before as { name?: string } | null;
  return a?.name ?? b?.name ?? "";
}

/** A campaign's title from what the audit row kept (15b). */
/** "1 person" or "12 people"; no number reads "people". */
function peopleCount(n: number | undefined): string {
  if (typeof n !== "number") return "people";
  return n === 1 ? "1 person" : `${n.toLocaleString("en-IN")} people`;
}

function campaignName(item: AuditItem): string {
  const a = item.after as { title?: string } | null;
  const b = item.before as { title?: string } | null;
  return a?.title ?? b?.title ?? "";
}

/** A campaign email's subject in quotes, from what the audit row kept (15d). */
function emailSubject(item: AuditItem): string {
  const a = item.after as { subject?: string } | null;
  const b = item.before as { subject?: string } | null;
  const s = a?.subject ?? b?.subject;
  return s ? `"${s}"` : "";
}

/** A size chart's name from what the audit row kept (Phase 4). */
function chartName(item: AuditItem): string {
  for (const side of [item.after, item.before]) {
    const n = side && typeof side === "object" ? (side as { name?: unknown }).name : undefined;
    if (typeof n === "string" && n.trim()) return n.trim();
  }
  return "";
}
