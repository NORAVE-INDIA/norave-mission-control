"use client";

import { Check, Images, Minus } from "lucide-react";
import { memo, useState } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type CodeTarget, type PickSize, useDiscountPickable } from "../api/discounts";
import { toggleTarget } from "../lib/discount-draft";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  chosen: CodeTarget[];
  /** What the code covers now, with today's price of each size and product seen, for the live example. */
  onChange: (targets: CodeTarget[], prices: Record<string, number>) => void;
};

/** One product and its sizes from the search, grouped. */
export type Group = { product_id: string; product_name: string; thumb_url: string | null; sizes: PickSize[] };

export function groupOf(items: PickSize[]): Group[] {
  const out: Group[] = [];
  for (const s of items) {
    const last = out.at(-1);
    if (last && last.product_id === s.product_id) last.sizes.push(s);
    else out.push({ product_id: s.product_id, product_name: s.product_name, thumb_url: s.thumb_url, sizes: [s] });
  }
  return out;
}

const targetOf = (s: PickSize): CodeTarget => ({ product_id: s.product_id, variant_id: s.variant_id, product_name: s.product_name, variant_label: s.label });
const wholeOf = (g: Group): CodeTarget => ({ product_id: g.product_id, variant_id: "", product_name: g.product_name, variant_label: "" });
const price = (p: number) => (p > 0 ? formatPaise(p) : "No price");

type CardProps = { group: Group; chosen: CodeTarget[]; onToggle: (t: CodeTarget, sizes: CodeTarget[]) => void };

/**
 * One product: its photo, name and sizes. The card picks every size, now and later; a size under it picks that size
 * alone, and a second tap takes it off (owner, 9 Dec 2026).
 */
const ProductCard = memo(function ProductCard({ group: g, chosen, onToggle }: CardProps) {
  const mine = chosen.filter((t) => t.product_id === g.product_id);
  const whole = mine.some((t) => t.variant_id === "");
  const some = !whole && mine.length > 0;
  const sizes = g.sizes.map(targetOf);
  const from = Math.min(...g.sizes.map((s) => s.price_paise).filter((p) => p > 0));
  const count = `${g.sizes.length} ${g.sizes.length === 1 ? "size" : "sizes"}`;
  const line = whole ? "Every size, and sizes added later" : some ? `${mine.length} of ${count}` : `${count}${Number.isFinite(from) ? `, from ${formatPaise(from)}` : ""}`;
  return (
    <li className={cn("border transition-colors duration-150", whole ? "border-foreground bg-surface" : some ? "border-border-strong" : "border-border")}>
      <button
        type="button"
        role="checkbox"
        aria-checked={whole ? true : some ? "mixed" : false}
        aria-label={`Every size of ${g.product_name}`}
        onClick={() => onToggle(wholeOf(g), sizes)}
        className="flex w-full items-center gap-3 p-3 text-left outline-none transition-[background-color,transform] duration-150 ease-out hover:bg-surface active:scale-[0.99] focus-visible:ring-2 focus-visible:ring-ring motion-reduce:active:scale-100"
      >
        <span className="grid size-14 shrink-0 place-items-center overflow-hidden bg-surface-strong ring-1 ring-border">
          {g.thumb_url ? (
            // Served from the media bucket, already resized.
            // eslint-disable-next-line @next/next/no-img-element
            <img src={g.thumb_url} alt="" width={56} height={56} loading="lazy" decoding="async" className="size-full object-cover" />
          ) : (
            <Images aria-hidden strokeWidth={1.25} className="size-5 text-muted-foreground" />
          )}
        </span>
        <span className="grid min-w-0 flex-1 gap-0.5">
          <span className="truncate text-sm font-medium text-foreground">{g.product_name}</span>
          <span className="text-xs text-muted-foreground">{line}</span>
        </span>
        <span aria-hidden className={cn("grid size-5 shrink-0 place-items-center border transition-colors duration-150", whole || some ? "border-foreground bg-foreground text-background" : "border-border")}>
          {whole ? <Check strokeWidth={2.5} className="size-3" /> : some ? <Minus strokeWidth={2.5} className="size-3" /> : null}
        </span>
      </button>
      <ul className="flex flex-wrap gap-2 border-t border-border px-3 py-2.5" aria-label={`Sizes of ${g.product_name}`}>
        {g.sizes.map((s, i) => {
          const on = whole || mine.some((t) => t.variant_id === s.variant_id);
          return (
            <li key={s.variant_id}>
              <button
                type="button"
                role="checkbox"
                aria-checked={on}
                onClick={() => onToggle(sizes[i], sizes)}
                className={cn(
                  "inline-flex min-h-11 items-center gap-1.5 border px-3 text-sm outline-none transition-[background-color,border-color,color,transform] duration-150 ease-out active:scale-[0.97] focus-visible:ring-2 focus-visible:ring-ring motion-reduce:active:scale-100 sm:min-h-9",
                  on ? "border-foreground bg-foreground text-background" : "border-border hover:bg-surface",
                )}
              >
                {on ? <Check aria-hidden strokeWidth={2} className="size-3.5" /> : null}
                {s.label}
                <span className={cn("text-xs tabular-nums", on ? "text-background/70" : "text-muted-foreground")}>{price(s.price_paise)}</span>
              </button>
            </li>
          );
        })}
      </ul>
    </li>
  );
});

/**
 * Redeem codes: choose what a code covers (Phase 7, step 7a, redrawn 9 Dec 2026). Find a product by name or SKU; tap
 * its card for every size, or tap only the sizes it should cover. Tap again to take one off.
 */
export function PickSizesDialog({ open, onOpenChange, chosen, onChange }: Props) {
  const [q, setQ] = useState("");
  const found = useDiscountPickable(q, open);
  const items = found.data?.items ?? [];
  const groups = groupOf(items);
  const toggle = (t: CodeTarget, sizes: CodeTarget[]) => {
    const prices: Record<string, number> = {};
    for (const s of items) {
      prices[s.variant_id] = s.price_paise;
      prices[s.product_id] ??= s.price_paise;
    }
    onChange(toggleTarget(chosen, t, sizes), prices);
  };
  const products = new Set(chosen.map((t) => t.product_id)).size;
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="gap-3 sm:max-w-xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="font-display text-lg">Which pieces does it work on?</DialogTitle>
          <DialogDescription>Tap a product for every size, or tap only the sizes you want. Tap again to take one off.</DialogDescription>
        </DialogHeader>
        <DebouncedSearch value={q} onCommit={setQ} label="Search products by name or SKU" placeholder="Search name or SKU" />
        <div className="-mx-1 max-h-[55dvh] overflow-y-auto px-1" aria-live="polite" aria-busy={found.isFetching}>
          {found.isPending ? (
            <PickSizesSkeleton />
          ) : found.error ? (
            <p role="alert" className="text-sm text-danger">
              {errorMessage(found.error)}
            </p>
          ) : groups.length === 0 ? (
            <p className="py-6 text-center text-sm text-muted-foreground">{q ? "No product matches." : "No products yet."}</p>
          ) : (
            <ul className="grid gap-2">
              {groups.map((g) => (
                <ProductCard key={g.product_id} group={g} chosen={chosen} onToggle={toggle} />
              ))}
            </ul>
          )}
        </div>
        <div className="flex items-center justify-between gap-3 border-t border-border pt-3">
          <p className="text-xs text-muted-foreground" aria-live="polite">
            {products === 0 ? "Nothing chosen yet." : `${products} ${products === 1 ? "product" : "products"} chosen.`}
          </p>
          <Button type="button" className="h-11 gap-2 px-4 sm:h-9" onClick={() => onOpenChange(false)}>
            <Check aria-hidden strokeWidth={1.75} />
            Done
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

/** The picker while products load: cards with a photo, a name and a row of sizes. */
export function PickSizesSkeleton() {
  return (
    <ul aria-label="Loading" className="grid gap-2">
      {Array.from({ length: 3 }, (_, i) => (
        <li key={i} className="border border-border">
          <div className="flex items-center gap-3 p-3">
            <Skeleton className="size-14 shrink-0" />
            <div className="grid flex-1 gap-1.5">
              <Skeleton className={cn("h-4", skeletonWidth(i))} />
              <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
            </div>
          </div>
          <div className="flex gap-2 border-t border-border px-3 py-2.5">
            {Array.from({ length: 3 }, (_, j) => (
              <Skeleton key={j} className="h-9 w-20" />
            ))}
          </div>
        </li>
      ))}
    </ul>
  );
}
