"use client";

import { Skeleton } from "@/components/ui/skeleton";
import { formatDate } from "@/lib/format";
import { groupedBarcode } from "@/lib/barcode";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import type { HsnRow, InvoiceInput, Totals } from "../api/invoices";
import { signatureSrc } from "../api/seller";

/** The seller as the paper prints it: the copy kept on an issued invoice, or the current details on a draft. */
export type PaperSeller = {
  legal_name: string;
  trade_name: string;
  gstin: string;
  state_code: string;
  state_name: string;
  address_line1: string;
  address_line2: string;
  city: string;
  pincode: string;
  email: string;
  phone: string;
  signature_id: string | null;
  signatory_name: string;
  signatory_title: string;
  terms: string;
  footer: string;
};

export type PaperLine = {
  description: string;
  sku: string;
  /** The size's barcode copied when the invoice was issued (Phase 3); absent on drafts and older invoices. */
  barcode?: string;
  hsn: string;
  quantity: number;
  unit: string;
  price_paise: number;
  discount_paise: number;
  rate_bp: number;
  taxable_paise: number;
  cgst_paise: number;
  sgst_paise: number;
  igst_paise: number;
  total_paise: number;
};

type Props = {
  seller: PaperSeller | null;
  status: "draft" | "issued" | "cancelled" | "discarded";
  number: string | null;
  /** YYYY-MM-DD, or null for "the day it is issued". */
  date: string | null;
  input: InvoiceInput;
  placeCode: string;
  placeName: string;
  interstate: boolean;
  lines: PaperLine[];
  totals: Totals;
  words: string;
  hsn: HsnRow[];
  /** The seller details are still loading (a draft), so the header waits instead of saying they are missing. */
  sellerPending?: boolean;
  className?: string;
};

const pct = (bp: number) => `${bp / 100}%`;

function dateText(d: string | null): string {
  if (!d) return "On issue";
  const t = new Date(`${d}T12:00:00+05:30`);
  return Number.isNaN(t.getTime()) ? d : formatDate(t);
}

function Address({ lines }: { lines: string[] }) {
  return (
    <>
      {lines.filter(Boolean).map((l, i) => (
        <span key={i} className="block">
          {l}
        </span>
      ))}
    </>
  );
}

function Label({ children }: { children: React.ReactNode }) {
  return <span className="block text-[0.65rem] tracking-[0.2em] text-muted-foreground uppercase">{children}</span>;
}

/**
 * The invoice as it prints: black and white, seller and buyer, the lines with their tax, the tax by HSN code,
 * the amount in words and the signature. A draft says so across the top; a cancelled invoice says so too.
 */
export function InvoicePaper({ seller, status, number, date, input, placeCode, placeName, interstate, lines, totals, words, hsn, sellerPending, className }: Props) {
  const unit = (u: string) => (u === "PRS" ? "Pairs" : u === "SET" ? "Sets" : "Pcs");
  const ship = !input.ship_same;
  return (
    <article aria-label={number ? `Invoice ${number}` : "Draft invoice"} className={cn("relative min-w-0 border border-border bg-background p-4 text-foreground sm:p-6", className)}>
      {status !== "issued" ? (
        <p className="mb-4 border border-border bg-surface px-3 py-2 text-center text-xs tracking-[0.25em] uppercase">
          {status === "cancelled" ? "Cancelled" : status === "discarded" ? "Discarded draft" : "Draft, not issued yet"}
        </p>
      ) : null}
      {/* Letterhead: the seller centred over a double rule that frames the document title. */}
      <header className="text-center">
        {sellerPending ? (
          <Skeleton className="mx-auto h-6 w-48" />
        ) : (
          <p className="font-display text-xl tracking-[0.3em] text-balance uppercase">{seller?.trade_name || "Seller details missing"}</p>
        )}
        {seller ? (
          <div className="mt-2 grid gap-0.5 text-xs leading-relaxed text-muted-foreground">
            <p className="text-pretty">
              {[seller.legal_name, seller.address_line1, seller.address_line2, [seller.city, seller.pincode].filter(Boolean).join(" ")].filter(Boolean).join(" · ")}
            </p>
            <p className="tabular-nums">
              GSTIN {seller.gstin} · {seller.state_name} ({seller.state_code})
            </p>
            {seller.email || seller.phone ? <p>{[seller.email, seller.phone].filter(Boolean).join(" · ")}</p> : null}
          </div>
        ) : null}
        <div className="mt-4 border-t-2 border-b border-foreground py-2">
          <p className="font-display text-sm tracking-[0.3em] uppercase">Tax invoice</p>
          <p className="text-[0.65rem] tracking-[0.2em] text-muted-foreground uppercase">Original for recipient</p>
        </div>
      </header>

      <div className="grid gap-4 border-b border-border py-4 text-xs leading-relaxed sm:grid-cols-[minmax(0,1fr)_auto]">
        <div className={cn("grid min-w-0 gap-4", ship && "sm:grid-cols-2")}>
          <div className="min-w-0">
            <Label>Bill to</Label>
            <span className="mt-1 block text-sm text-foreground">{input.buyer_name || "Buyer's name"}</span>
            <Address lines={[input.bill_line1, input.bill_line2, [input.bill_city, input.bill_pincode].filter(Boolean).join(" ")]} />
            {input.buyer_gstin ? <span className="block">GSTIN {input.buyer_gstin}</span> : null}
            {input.buyer_phone ? <span className="block tabular-nums">{input.buyer_phone}</span> : null}
          </div>
          {ship ? (
            <div className="min-w-0">
              <Label>Ship to</Label>
              <span className="mt-1 block text-sm text-foreground">{input.ship_name || input.buyer_name || "Name"}</span>
              <Address lines={[input.ship_line1, input.ship_line2, [input.ship_city, input.ship_pincode].filter(Boolean).join(" ")]} />
            </div>
          ) : null}
        </div>
        <dl className="grid h-fit grid-cols-[auto_auto] gap-x-3 gap-y-0.5 sm:justify-end">
          <dt className="text-muted-foreground">Number</dt>
          <dd className="text-right tabular-nums">{number ?? "Given on issue"}</dd>
          <dt className="text-muted-foreground">Date</dt>
          <dd className="text-right tabular-nums">{dateText(date)}</dd>
          <dt className="text-muted-foreground">Place of supply</dt>
          <dd className="text-right">{placeName ? `${placeName} (${placeCode})` : "Not chosen"}</dd>
          <dt className="text-muted-foreground">Reverse charge</dt>
          <dd className="text-right">No</dd>
          {input.reference ? (
            <>
              <dt className="text-muted-foreground">{input.source === "amazon_order" ? "Amazon order" : "Order"}</dt>
              <dd className="text-right tabular-nums">{input.reference}</dd>
            </>
          ) : null}
        </dl>
      </div>

      {/* On a phone each line stacks, so the paper never slides sideways. */}
      <ol aria-label="Lines" className="divide-y divide-border border-b border-border sm:hidden">
        {lines.length === 0 ? <li className="py-6 text-center text-xs text-muted-foreground">No lines yet</li> : null}
        {lines.map((l, i) => (
          <li key={i} className="grid gap-2 py-3 text-xs">
            <div className="flex items-baseline justify-between gap-3">
              <span className="min-w-0 text-foreground">
                <span className="text-muted-foreground tabular-nums">{i + 1}.</span> {l.description || "Item"}
              </span>
              <span className="shrink-0 font-medium tabular-nums">{formatPaise(l.total_paise)}</span>
            </div>
            {l.sku || l.barcode || l.discount_paise > 0 ? (
              <div className="text-muted-foreground">
                {l.sku ? <span className="block">{l.sku}</span> : null}
                {l.barcode ? <span className="block font-mono tabular-nums">Barcode {groupedBarcode(l.barcode)}</span> : null}
                {l.discount_paise > 0 ? <span className="block">Discount {formatPaise(l.discount_paise)}</span> : null}
              </div>
            ) : null}
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-0.5">
              <dt className="text-muted-foreground">HSN</dt>
              <dd className="text-right tabular-nums">{l.hsn}</dd>
              <dt className="text-muted-foreground">Quantity and price</dt>
              <dd className="text-right tabular-nums">
                {l.quantity} {unit(l.unit)} at {formatPaise(l.price_paise)}
              </dd>
              <dt className="text-muted-foreground">Taxable</dt>
              <dd className="text-right tabular-nums">{formatPaise(l.taxable_paise)}</dd>
              <dt className="text-muted-foreground">GST {pct(l.rate_bp)}</dt>
              <dd className="text-right tabular-nums">{formatPaise(l.cgst_paise + l.sgst_paise + l.igst_paise)}</dd>
            </dl>
          </li>
        ))}
      </ol>
      <div className="-mx-4 hidden overflow-x-auto px-4 sm:-mx-6 sm:block sm:px-6">
        <table className="w-full min-w-[32rem] border-collapse text-xs">
          <thead>
            <tr className="border-b border-border text-left text-muted-foreground">
              <th className="py-2 pr-2 font-normal">#</th>
              <th className="py-2 pr-2 font-normal">Item</th>
              <th className="py-2 pr-2 font-normal">HSN</th>
              <th className="py-2 pr-2 text-right font-normal">Qty</th>
              <th className="py-2 pr-2 text-right font-normal">Price</th>
              <th className="py-2 pr-2 text-right font-normal">Taxable</th>
              <th className="py-2 pr-2 text-right font-normal">GST</th>
              <th className="py-2 text-right font-normal">Amount</th>
            </tr>
          </thead>
          <tbody>
            {lines.length === 0 ? (
              <tr>
                <td colSpan={8} className="py-6 text-center text-muted-foreground">
                  No lines yet
                </td>
              </tr>
            ) : (
              lines.map((l, i) => (
                <tr key={i} className="border-b border-border align-top">
                  <td className="py-2 pr-2 tabular-nums">{i + 1}</td>
                  <td className="py-2 pr-2">
                    <span className="block text-foreground">{l.description || "Item"}</span>
                    {l.sku ? <span className="block text-muted-foreground">{l.sku}</span> : null}
                    {l.barcode ? <span className="block font-mono text-muted-foreground tabular-nums">Barcode {groupedBarcode(l.barcode)}</span> : null}
                    {l.discount_paise > 0 ? <span className="block text-muted-foreground">Discount {formatPaise(l.discount_paise)}</span> : null}
                  </td>
                  <td className="py-2 pr-2 tabular-nums">{l.hsn}</td>
                  <td className="py-2 pr-2 text-right tabular-nums">
                    {l.quantity} {unit(l.unit)}
                  </td>
                  <td className="py-2 pr-2 text-right tabular-nums">{formatPaise(l.price_paise)}</td>
                  <td className="py-2 pr-2 text-right tabular-nums">{formatPaise(l.taxable_paise)}</td>
                  <td className="py-2 pr-2 text-right tabular-nums">
                    <span className="block">{pct(l.rate_bp)}</span>
                    <span className="block text-muted-foreground">{formatPaise(l.cgst_paise + l.sgst_paise + l.igst_paise)}</span>
                  </td>
                  <td className="py-2 text-right tabular-nums">{formatPaise(l.total_paise)}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      <div className="grid gap-4 border-b border-border py-4 sm:grid-cols-[1fr_auto]">
        <p className="text-xs leading-relaxed">
          <Label>Amount in words</Label>
          <span className="mt-1 block text-foreground">{words}</span>
        </p>
        <dl className="grid grid-cols-[auto_auto] items-baseline gap-x-6 gap-y-1 text-xs sm:justify-end">
          <dt className="text-muted-foreground">Taxable value</dt>
          <dd className="text-right tabular-nums">{formatPaise(totals.taxable_paise)}</dd>
          {interstate ? (
            <>
              <dt className="text-muted-foreground">IGST</dt>
              <dd className="text-right tabular-nums">{formatPaise(totals.igst_paise)}</dd>
            </>
          ) : (
            <>
              <dt className="text-muted-foreground">CGST</dt>
              <dd className="text-right tabular-nums">{formatPaise(totals.cgst_paise)}</dd>
              <dt className="text-muted-foreground">SGST</dt>
              <dd className="text-right tabular-nums">{formatPaise(totals.sgst_paise)}</dd>
            </>
          )}
          <dt className="border-t border-border pt-1 font-medium">Total</dt>
          <dd className="border-t border-border pt-1 text-right text-sm font-medium tabular-nums">{formatPaise(totals.total_paise)}</dd>
        </dl>
      </div>

      {hsn.length > 0 ? (
        <div className="-mx-4 overflow-x-auto px-4 py-4 sm:-mx-6 sm:px-6">
          <Label>Tax by HSN code</Label>
          <table className="mt-2 w-full min-w-[28rem] border-collapse text-xs">
            <thead>
              <tr className="text-left text-muted-foreground">
                <th className="py-1 pr-2 font-normal">HSN</th>
                <th className="py-1 pr-2 text-right font-normal">Rate</th>
                <th className="py-1 pr-2 text-right font-normal">Taxable</th>
                {interstate ? <th className="py-1 text-right font-normal">IGST</th> : (
                  <>
                    <th className="py-1 pr-2 text-right font-normal">CGST</th>
                    <th className="py-1 text-right font-normal">SGST</th>
                  </>
                )}
              </tr>
            </thead>
            <tbody>
              {hsn.map((r) => (
                <tr key={`${r.hsn}-${r.rate_bp}`} className="tabular-nums">
                  <td className="py-1 pr-2">{r.hsn}</td>
                  <td className="py-1 pr-2 text-right">{pct(r.rate_bp)}</td>
                  <td className="py-1 pr-2 text-right">{formatPaise(r.taxable_paise)}</td>
                  {interstate ? <td className="py-1 text-right">{formatPaise(r.igst_paise)}</td> : (
                    <>
                      <td className="py-1 pr-2 text-right">{formatPaise(r.cgst_paise)}</td>
                      <td className="py-1 text-right">{formatPaise(r.sgst_paise)}</td>
                    </>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}

      <footer className="grid gap-4 border-t border-border pt-4 text-xs sm:grid-cols-[1fr_auto]">
        <div className="grid min-w-0 content-start gap-2 whitespace-pre-line">
          {input.notes ? <p className="text-foreground">{input.notes}</p> : null}
          {seller?.terms ? <p className="text-muted-foreground">{seller.terms}</p> : null}
        </div>
        <div className="grid justify-items-center gap-1 text-center">
          <span>For {seller?.trade_name || "the seller"}</span>
          <div className="flex h-16 w-44 items-center justify-center">
            {seller?.signature_id ? (
              // The signature is served by Mission Control behind login.
              // eslint-disable-next-line @next/next/no-img-element
              <img src={signatureSrc(seller.signature_id)} alt="Signature" className="max-h-16 max-w-44 object-contain dark:invert" />
            ) : (
              <span className="text-muted-foreground">No signature yet</span>
            )}
          </div>
          <span className="border-t border-border pt-1">{seller?.signatory_name || "Authorised signatory"}</span>
          {seller?.signatory_name ? <span className="text-muted-foreground">{seller.signatory_title}</span> : null}
        </div>
        {seller?.footer ? <p className="text-center text-muted-foreground sm:col-span-2">{seller.footer}</p> : null}
      </footer>
    </article>
  );
}
