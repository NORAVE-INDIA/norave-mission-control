"use client";

import { useState } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type CodeTarget, type PickSize, useDiscountPickable } from "../api/discounts";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  chosen: CodeTarget[];
  /** Adds a whole product (variant_id empty) or one size, with its name and today's price. */
  onPick: (t: CodeTarget, pricePaise: number) => void;
};

/** One product and its sizes from the search, grouped. */
type Group = { product_id: string; product_name: string; sizes: PickSize[] };

function groupOf(items: PickSize[]): Group[] {
  const out: Group[] = [];
  for (const s of items) {
    const last = out.at(-1);
    if (last && last.product_id === s.product_id) last.sizes.push(s);
    else out.push({ product_id: s.product_id, product_name: s.product_name, sizes: [s] });
  }
  return out;
}

const PICKED = "border-foreground bg-muted";

/**
 * Redeem codes: choose what a code covers (Phase 7, step 7a). Find a product by name or SKU, then add the whole
 * product (every size and colour) or only some of its sizes. A whole product already added covers its sizes.
 */
export function PickSizesDialog({ open, onOpenChange, chosen, onPick }: Props) {
  const [q, setQ] = useState("");
  const found = useDiscountPickable(q, open);
  const groups = groupOf(found.data?.items ?? []);
  const has = (productID: string, variantID: string) => chosen.some((t) => t.product_id === productID && t.variant_id === variantID);
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader className="pr-8">
          <DialogTitle className="font-display text-lg">Choose what the code covers</DialogTitle>
          <DialogDescription>Add a whole product, every size and colour, or only the sizes you pick.</DialogDescription>
        </DialogHeader>
        <DebouncedSearch value={q} onCommit={setQ} label="Search products by name or SKU" placeholder="Search name or SKU" />
        <div className="-mx-1 max-h-[55vh] overflow-y-auto px-1" aria-live="polite" aria-busy={found.isFetching}>
          {found.isPending ? (
            <ul aria-label="Loading" className="grid gap-2">
              {Array.from({ length: 4 }, (_, i) => (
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
          ) : groups.length === 0 ? (
            <p className="py-6 text-center text-sm text-muted-foreground">{q ? "No product matches." : "No products yet."}</p>
          ) : (
            <ul className="grid gap-3">
              {groups.map((g) => {
                const whole = has(g.product_id, "");
                return (
                  <li key={g.product_id} className="grid gap-2 border border-border p-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="text-sm font-medium text-foreground">{g.product_name}</span>
                      <Button
                        type="button"
                        variant="outline"
                        className={cn("h-11 px-3 sm:h-8", whole && PICKED)}
                        aria-pressed={whole}
                        disabled={whole}
                        onClick={() => onPick({ product_id: g.product_id, variant_id: "", product_name: g.product_name, variant_label: "" }, g.sizes[0]?.price_paise ?? 0)}
                      >
                        {whole ? "Every size added" : "Add every size"}
                      </Button>
                    </div>
                    <ul className="flex flex-wrap gap-2" aria-label={`Sizes of ${g.product_name}`}>
                      {g.sizes.map((s) => {
                        const picked = whole || has(s.product_id, s.variant_id);
                        return (
                          <li key={s.variant_id}>
                            <button
                              type="button"
                              aria-pressed={picked}
                              disabled={picked}
                              onClick={() => onPick({ product_id: s.product_id, variant_id: s.variant_id, product_name: s.product_name, variant_label: s.label }, s.price_paise)}
                              className={cn(
                                "inline-flex min-h-11 items-center gap-2 border border-border px-3 text-sm transition-colors hover:bg-muted/60 disabled:cursor-default sm:min-h-9",
                                picked && PICKED,
                              )}
                            >
                              {s.label}
                              <span className="text-xs text-muted-foreground tabular-nums">{s.price_paise > 0 ? formatPaise(s.price_paise) : "No price"}</span>
                            </button>
                          </li>
                        );
                      })}
                    </ul>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
        <div className="flex justify-end">
          <Button type="button" className="h-11 px-4 sm:h-9" onClick={() => onOpenChange(false)}>
            Done
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
