"use client";

import { useState } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { useInvoiceProducts, type ProductSize } from "../api/invoices";

type Props = { open: boolean; onOpenChange: (open: boolean) => void; onPick: (size: ProductSize) => void };

function rateText(p: ProductSize): string {
  if (p.rate_bp === null) return "No GST rate";
  if (p.over_rate_bp !== null && p.band_limit_paise !== null) return `${p.rate_bp / 100}% up to ${formatPaise(p.band_limit_paise)} a piece, ${p.over_rate_bp / 100}% over`;
  return `GST ${p.rate_bp / 100}%`;
}

/** Finds a size by product name or SKU and puts it on the invoice with today's price, HSN and GST rate. */
export function ProductPicker({ open, onOpenChange, onPick }: Props) {
  const [q, setQ] = useState("");
  const found = useInvoiceProducts(q, open);
  const items = found.data?.items ?? [];
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader className="pr-8">
          <DialogTitle className="font-display text-lg">Add from products</DialogTitle>
          <DialogDescription>Today&apos;s price, the HSN code and the GST rate come from the product.</DialogDescription>
        </DialogHeader>
        <DebouncedSearch value={q} onCommit={setQ} label="Search products by name or SKU" placeholder="Search name or SKU" />
        <div className="-mx-1 max-h-[55vh] overflow-y-auto px-1" aria-live="polite" aria-busy={found.isFetching}>
          {found.isPending ? (
            <ul aria-label="Loading" className="grid gap-2">
              {Array.from({ length: 5 }, (_, i) => (
                <li key={i} className="grid gap-1.5 border border-border p-3">
                  <Skeleton className={cn("h-4", skeletonWidth(i))} />
                  <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
                </li>
              ))}
            </ul>
          ) : found.error ? (
            <p role="alert" className="text-sm text-danger">
              {errorMessage(found.error)}
            </p>
          ) : items.length === 0 ? (
            <p className="py-6 text-center text-sm text-muted-foreground">{q ? "No product matches." : "No products yet."}</p>
          ) : (
            <ul className="grid gap-2">
              {items.map((p) => (
                <li key={p.variant_id}>
                  <button
                    type="button"
                    disabled={p.problem !== ""}
                    onClick={() => {
                      onPick(p);
                      onOpenChange(false);
                    }}
                    className="grid min-h-11 w-full gap-0.5 border border-border p-3 text-left transition-[background-color,transform] duration-150 ease-out hover:bg-surface active:scale-[0.99] disabled:active:scale-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foreground disabled:cursor-not-allowed disabled:opacity-60"
                  >
                    <span className="flex flex-wrap items-baseline justify-between gap-x-3">
                      <span className="text-sm text-foreground">{p.description}</span>
                      <span className="text-sm tabular-nums">{formatPaise(p.price_paise)}</span>
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {[p.sku, p.hsn ? `HSN ${p.hsn}` : "", p.rate_bp !== null ? rateText(p) : "", p.draft ? "Not on the store yet" : ""].filter(Boolean).join(", ")}
                    </span>
                    {p.problem ? <span className="text-xs text-danger">{p.problem}</span> : null}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
