"use client";

import { Package, PackageSearch, Rows3 } from "lucide-react";
import { memo, useCallback, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import type { Side } from "@/components/shared/side-tabs";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { Pagination } from "@/components/shared/pagination";
import { StockBadge } from "@/components/shared/stock-badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import { useProducts } from "../api/hooks";
import type { ProductSummary } from "../api/schemas";
import { fitsSide, madeForText } from "../lib/made-for";
import { DEFAULT_FILTERS } from "../lib/product-filters";
import { ProductThumb } from "./product-row-parts";

const SIZES = [20, 50] as const;
export const MAX_PRODUCTS_IN_COLLECTION = 500;

type Scope = "homeless" | "all";
const SCOPES = [
  { value: "homeless", label: "In no category", icon: PackageSearch },
  { value: "all", label: "All products", icon: Rows3 },
] as const;

/** off says why it cannot be ticked: there already, or made for the other side. */
type RowProps = { product: ProductSummary; picked: boolean; already: boolean; off?: string; onToggle: (product: ProductSummary) => void };

const Row = memo(function Row({ product, picked, already, off, onToggle }: RowProps) {
  const id = `add-${product.id}`;
  return (
    <li className="flex min-h-14 items-center gap-3 border-b border-border px-4 py-2 last:border-b-0 sm:px-5">
      <Checkbox id={id} checked={picked || already} disabled={!!off} onCheckedChange={() => onToggle(product)} />
      <label htmlFor={id} className={cn("flex min-w-0 flex-1 cursor-pointer items-center gap-3", off && "cursor-not-allowed opacity-60")}>
        <ProductThumb url={product.image_url} />
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-medium text-foreground">{product.name}</span>
          <span className="block truncate text-xs text-muted-foreground">{off ?? product.slug}</span>
        </span>
        <StockBadge state={product.stock_state} />
      </label>
    </li>
  );
});

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Products already in the collection (or the look). */
  exclude: readonly string[];
  /** The ids in the order ticked, and the products themselves for a screen that shows them before saving. */
  onPick: (ids: string[], products: ProductSummary[]) => void;
  /** Wording and limit. The defaults are for a collection. */
  title?: string;
  description?: string;
  alreadyText?: string;
  max?: number;
  /** Offers a switch between the products in no category and all of them, starting on this one. */
  scope?: Scope;
  /** For a list on one side of the store: a piece made for the other side is greyed, with why. */
  side?: Side | "both";
};

/** Said when more are ticked than fit; the limit counts what is there already. */
export const roomText = (room: number) => (room <= 0 ? "It is full. Remove one first." : room === 1 ? "Only 1 more fits here." : `Only ${room} more fit here.`);

type BodyProps = Required<Pick<Props, "exclude" | "onPick" | "alreadyText" | "max">> & { onClose: () => void; scope?: Scope; side: Side | "both" };

function Body({ exclude, onPick, onClose, alreadyText, max, scope: startScope, side }: BodyProps) {
  const [scope, setScope] = useState(startScope);
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [size, setSize] = useState<(typeof SIZES)[number]>(20);
  const [picked, setPicked] = useState<ProductSummary[]>([]);
  const list = useProducts({ ...DEFAULT_FILTERS, q, page, size, sort: "name", collection: scope === "homeless" ? "none" : "" }, true);
  const toggle = useCallback((p: ProductSummary) => setPicked((now) => (now.some((x) => x.id === p.id) ? now.filter((x) => x.id !== p.id) : [...now, p])), []);
  const have = new Set(exclude);
  const data = list.data;
  const room = max - exclude.length;

  return (
    <>
      <div className="grid gap-3 border-b border-border p-4 sm:px-5">
        {scope ? <ChoiceToggle label="Which products" options={SCOPES} value={scope} onChange={(v) => { setScope(v); setPage(1); }} /> : null}
        <DebouncedSearch value={q} onCommit={(v) => { setQ(v); setPage(1); }} label="Search products by name, web address or SKU" placeholder="Search name, web address or SKU" />
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        {list.isPending ? (
          <div aria-busy aria-label="Loading" className="divide-y divide-border">
            {Array.from({ length: 6 }, (_, i) => (
              <div key={i} className="flex items-center gap-3 px-5 py-3">
                <Skeleton className="size-4" />
                <Skeleton className="size-12" />
                <Skeleton className={cn("h-4", skeletonWidth(i))} />
              </div>
            ))}
          </div>
        ) : list.isError && !data ? (
          <LoadFailed icon={Package} title="The products did not load" error={list.error} onRetry={() => void list.refetch()} />
        ) : data && data.items.length === 0 ? (
          <EmptyState icon={Package} title={q ? "No products match" : scope === "homeless" ? "Every product is in a category" : "No products yet"} text={q ? `Nothing found for "${q}".` : scope === "homeless" ? "Switch to All products to add more." : "Make a product first, then add it here."} />
        ) : data ? (
          <ul aria-label="Products" aria-busy={list.isFetching} className={cn(list.isFetching && "opacity-60 transition-opacity")}>
            {data.items.map((p) => (
              <Row key={p.id} product={p} picked={picked.some((x) => x.id === p.id)} already={have.has(p.id)} off={have.has(p.id) ? alreadyText : fitsSide(p.made_for, side) ? undefined : `${madeForText(p.made_for)}. Change that on its page to add it.`} onToggle={toggle} />
            ))}
          </ul>
        ) : null}
      </div>
      {data && data.total > size ? <Pagination page={page} size={size} total={data.total} sizes={SIZES} onPageChange={setPage} onSizeChange={(s) => { setSize(s); setPage(1); }} /> : null}
      <footer className="flex flex-col gap-3 border-t border-border bg-background p-4 pb-[max(1rem,env(safe-area-inset-bottom))] sm:flex-row sm:items-center sm:justify-between sm:px-5">
        <p role="status" aria-live="polite" className={cn("text-xs tabular-nums", picked.length > room ? "text-danger" : "text-muted-foreground")}>
          {picked.length > room ? roomText(room) : `${picked.length} picked`}
        </p>
        <div className="flex flex-col-reverse gap-2 sm:flex-row">
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={onClose}>
            Cancel
          </Button>
          <Button type="button" className="h-11 px-4 sm:h-9" disabled={picked.length === 0 || picked.length > room} onClick={() => { onPick(picked.map((p) => p.id), picked); onClose(); }}>
            {picked.length > 1 ? `Add ${picked.length} products` : "Add product"}
          </Button>
        </div>
      </footer>
    </>
  );
}

/** Search the products, tick the ones to add. Products already in the collection show as added. */
export function AddProductsDialog({
  open,
  onOpenChange,
  exclude,
  onPick,
  title = "Add products",
  description = "Tick the products to put in this collection.",
  alreadyText = "Already in this collection",
  max = MAX_PRODUCTS_IN_COLLECTION,
  scope,
  side = "both",
}: Props) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="top-auto bottom-0 left-0 flex max-h-[92dvh] w-full max-w-full translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-b-none p-0 max-sm:data-closed:slide-out-to-bottom-8 max-sm:data-open:slide-in-from-bottom-8 sm:top-1/2 sm:bottom-auto sm:left-1/2 sm:h-[min(40rem,calc(100dvh-4rem))] sm:max-w-xl sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-xl"
      >
        <header className="border-b border-border px-4 py-3 sm:px-5">
          <DialogTitle className="font-display text-lg leading-snug">{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </header>
        {open ? <Body exclude={exclude} onPick={onPick} alreadyText={alreadyText} max={max} scope={scope} side={side} onClose={() => onOpenChange(false)} /> : null}
      </DialogContent>
    </Dialog>
  );
}
