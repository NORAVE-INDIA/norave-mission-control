import { apiGet } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";

import { barcodeLookupSchema, type BarcodeLookup } from "../api/schemas";

/** Where a scanned code leads: the product to open, or why it opens nothing (S17b Find). */
export type FindResult = { open: string } | { say: string };

/** Looks a 13 digit code up. Any role that sees products may. */
export function lookupBarcode(code: string): Promise<BarcodeLookup> {
  return apiGet(`/v1/barcodes/${encodeURIComponent(code)}`, barcodeLookupSchema);
}

function sizeOf(b: BarcodeLookup): string {
  return [b.size, b.colour].filter(Boolean).join(" ") || "its only size";
}

/** What a found code means for the person: open the product, or a plain line when the label is old or the product gone. */
export function findResult(b: BarcodeLookup): FindResult {
  const what = `${b.product_name}, ${sizeOf(b)}`;
  if (b.status === "retired") {
    // The day in IST from the full time, so a change just after midnight is not dated the day before.
    const d = b.retired_at ? new Date(b.retired_at) : null;
    const when = d && !Number.isNaN(d.getTime()) ? ` on ${formatDateIst(d)}` : "";
    const now = b.replaced_by ? ` Its barcode is now ${b.replaced_by}.` : "";
    return { say: `This label was replaced${when}. Reprint the label for ${what}.${now}` };
  }
  if (b.product_deleted) return { say: `This barcode is on ${what}, which is in the trash.` };
  if (b.variant_status !== "active") return { say: `This barcode is on ${what}, a size that is archived. Restore the size to sell it again.` };
  return { open: `/products/${b.product_id}` };
}
