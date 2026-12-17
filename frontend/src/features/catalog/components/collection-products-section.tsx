"use client";

import { Package, Plus, X } from "lucide-react";
import { memo, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { SortableList } from "@/components/shared/sortable-list";
import { RollText } from "@/components/shared/dropdown/roll-text";
import { PublishStatus } from "@/components/shared/publish-status";
import { StockBadge } from "@/components/shared/stock-badge";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";

import { useSetCollectionProducts } from "../api/collection-hooks";
import type { Collection, CollectionProduct } from "../api/collection-schemas";
import { liveCountLine } from "../lib/live-count";
import { AddProductsDialog } from "./add-products-dialog";
import { ProductThumb } from "./product-row-parts";

type RowProps = { product: CollectionProduct; disabled: boolean; onRemove: (id: string) => void };

const Row = memo(function Row({ product, disabled, onRemove }: RowProps) {
  return (
    <div className="flex min-w-0 items-center gap-3">
      <ProductThumb url={product.image_url} />
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm font-medium text-foreground">{product.name}</p>
        <div className="mt-1 flex flex-wrap items-center gap-1.5">
          <StockBadge state={product.stock_state} />
          {/* A piece that is not published stays off the store even inside a live category. */}
          {product.status === "active" ? null : <PublishStatus status={product.status} />}
        </div>
      </div>
      <Button type="button" variant="ghost" size="icon" aria-label={`Remove ${product.name} from this collection`} disabled={disabled} onClick={() => onRemove(product.id)} className="size-11 shrink-0 sm:size-9">
        <X aria-hidden strokeWidth={1.5} />
      </Button>
    </div>
  );
});

/** The products in a collection, in display order. Add, remove and move all save at once, and roll back with a message if refused. */
export const CollectionProductsSection = memo(function CollectionProductsSection({ collection, disabled }: { collection: Collection; disabled: boolean }) {
  const save = useSetCollectionProducts(collection.id);
  const [shown, setShown] = useState<CollectionProduct[] | null>(null);
  const [adding, setAdding] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const products = shown ?? collection.products;

  const apply = (ids: string[], optimistic: CollectionProduct[] | null) => {
    setProblem(null);
    setShown(optimistic);
    save.mutate(ids, { onError: (e) => setProblem(`The products were not saved. ${errorMessage(e)}`), onSettled: () => setShown(null) });
  };
  const reorder = (ids: string[]) => apply(ids, ids.map((id) => products.find((p) => p.id === id)).filter((p): p is CollectionProduct => p !== undefined));
  const remove = (id: string) => {
    const next = products.filter((p) => p.id !== id);
    apply(next.map((p) => p.id), next);
  };

  return (
    <section id="coll-products" aria-labelledby="coll-products-title" className="scroll-mt-32 border border-border bg-background">
      <header className="flex flex-wrap items-start justify-between gap-3 border-b border-border px-4 py-3 sm:px-5">
        <div>
          <h2 id="coll-products-title" tabIndex={-1} className="flex items-center gap-2 font-display text-lg leading-snug text-foreground outline-none"><TitleIcon icon={Package} />
            Products in this collection
          </h2>
          <p className="mt-0.5 text-sm text-muted-foreground">The order here is the order the store shows. Changes save straight away.</p>
          <p className="mt-1 text-sm text-foreground tabular-nums">
            <RollText text={liveCountLine(products.length, products.filter((p) => p.status === "active").length)} direction={1} animate />
          </p>
        </div>
        {disabled ? null : (
          <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={save.isPending} onClick={() => setAdding(true)}>
            <Plus aria-hidden strokeWidth={1.5} />
            Add products
          </Button>
        )}
      </header>
      <div className="p-4 sm:p-5">
        {products.length === 0 ? (
          <p className="py-6 text-center text-sm text-muted-foreground">No products in this collection yet</p>
        ) : (
          <SortableList items={products} getId={(p) => p.id} getLabel={(p) => p.name} label="Products, in display order" disabled={disabled} pending={save.isPending} onReorder={reorder} renderItem={(p) => <Row product={p} disabled={disabled || save.isPending} onRemove={remove} />} />
        )}
        <p role="status" aria-live="polite" className={problem ? "mt-3 text-sm text-danger" : "sr-only"}>
          {problem ?? (save.isPending ? "Saving products" : "")}
        </p>
      </div>
      <AddProductsDialog open={adding} onOpenChange={setAdding} exclude={products.map((p) => p.id)} scope="all" onPick={(ids) => apply([...products.map((p) => p.id), ...ids], null)} />
    </section>
  );
});
