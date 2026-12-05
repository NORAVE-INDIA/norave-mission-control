import type { Seller } from "../api/seller";

/** A saved seller page for component tests. */
export function sellerPage(over: Partial<NonNullable<Seller["profile"]>> | null = {}): Seller {
  const profile =
    over === null
      ? null
      : {
          id: "s1", version: 3, legal_name: "Test Legal", trade_name: "NORAVE", gstin: "27AAPFU0939F1ZV", state_code: "27", state_name: "Maharashtra", pan: "AAPFU0939F",
          address_line1: "12 Market Road", address_line2: "", city: "Sometown", pincode: "100001", email: "", phone: "", logo_asset_id: null, logo_url: null, signature: null,
          signatory_name: "", signatory_title: "Authorised signatory", series_prefix: "NRV", terms: "", footer: "", created_by_name: "Test Person", created_at: "2026-11-12T09:00:00Z", ...over,
        };
  return {
    profile,
    fy: "26-27",
    next_number: "NRV/26-27/00007",
    states: [{ code: "27", name: "Maharashtra" }],
    defaults: { terms: "Prices include GST.\nEvery piece is checked by hand before it leaves us.", footer: "Thank you. Made in small batches and finished by hand.", signatory_title: "Authorised signatory" },
    versions: profile ? [{ version: profile.version, trade_name: profile.trade_name, gstin: profile.gstin, series_prefix: profile.series_prefix, has_signature: false, created_by_name: "Test Person", created_at: "2026-11-12T09:00:00Z" }] : [],
  };
}
