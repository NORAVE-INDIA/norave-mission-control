"use client";

import { GalleryHorizontal, Shirt } from "lucide-react";
import Link from "next/link";
import { memo, useCallback, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { EmptyState } from "@/components/shared/empty-state";
import { SortableList } from "@/components/shared/sortable-list";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useAddToClothingRail, useRemoveFromClothingRail, useReorderClothingRail, type ClothingItem } from "../api/trending";
import { AddProductsDialog } from "./add-products-dialog";
import { ProductThumb } from "./product-row-parts";
import { RailPicturesDialog } from "./rail-pictures-dialog";
import { RailPreview } from "./rail-preview";

const BUTTON = "h-11 px-4 sm:h-9";

function picturesLine(item: ClothingItem): string {
  const p = item.pictures;
  const count = [p.front, p.back, p.side].filter(Boolean).length;
  const on = p.hang === "hanger" ? "on a shoulder hanger" : p.hang === "photo" ? "with the hanger in the photo" : "on a leather strap";
  if (item.show === "model") return `3D model, ${on}`;
  return count ? `${count} cut-out${count > 1 ? "s" : ""}, ${on}` : `Normal photo in a frame, ${on}`;
}

type RowProps = { item: ClothingItem; canManage: boolean; onPictures: (item: ClothingItem) => void; onRemove: (item: ClothingItem) => void };

const ClothingRow = memo(function ClothingRow({ item, canManage, onPictures, onRemove }: RowProps) {
  return (
    <div className={cn("flex min-w-0 items-center gap-3", !item.on_store && "opacity-60")}>
      <ProductThumb url={item.pictures.front?.thumb_url ?? item.image_url} />
      <div className="min-w-0 flex-1">
        <Link href={`/products/${item.product_id}`} className="flex min-h-11 flex-col justify-center text-sm font-medium text-foreground underline-offset-4 hover:underline focus-visible:underline">
          <span className="truncate">{item.name}</span>
          <span className="truncate text-xs font-normal text-muted-foreground">{picturesLine(item)}</span>
        </Link>
      </div>
      {item.on_store ? null : <Badge variant="outline">Not on the store</Badge>}
      {canManage ? (
        <>
          <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Rail pictures for ${item.name}`} onClick={() => onPictures(item)}>
            Pictures
          </Button>
          <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Take ${item.name} off the clothing rail`} onClick={() => onRemove(item)}>
            Take off
          </Button>
        </>
      ) : null}
    </div>
  );
});

type Props = { items: ClothingItem[]; max: number; canManage: boolean; onNotice: (msg: string) => void; onProblem: (msg: string | null) => void };

/**
 * The clothing rail's own products, in rail order: add any product, give each its cut-outs and what it hangs
 * from, move them, take them off. Every change shows on the store at once.
 */
export function ClothingRailSection({ items, max, canManage, onNotice, onProblem }: Props) {
  const add = useAddToClothingRail();
  const remove = useRemoveFromClothingRail();
  const reorder = useReorderClothingRail();
  const [adding, setAdding] = useState(false);
  // The id, not the item: the dialog then always sees the latest item, such as a 3D model just uploaded.
  const [picturingId, setPicturingId] = useState<string | null>(null);
  const picturing = items.find((i) => i.product_id === picturingId) ?? null;

  const onRemove = useCallback(
    (item: ClothingItem) => {
      onProblem(null);
      remove.mutate({ id: item.product_id, name: item.name }, { onSuccess: () => onNotice(`${item.name} is off the clothing rail.`), onError: (e) => onProblem(`That did not save. ${errorMessage(e)}`) });
    },
    [remove, onNotice, onProblem],
  );
  const onPictures = useCallback((item: ClothingItem) => setPicturingId(item.product_id), []);
  const onReorder = (ids: string[]) => {
    onProblem(null);
    reorder.mutate(ids, { onError: (e) => onProblem(e instanceof ApiError && e.code === "STALE_ORDER" ? e.message : `The order was not saved. ${errorMessage(e)}`) });
  };
  const full = items.length >= max;

  return (
    <section aria-labelledby="clothing-heading" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h2 id="clothing-heading" className="flex items-center gap-2 font-display text-lg text-foreground"><TitleIcon icon={GalleryHorizontal} />On the clothing rail</h2>
        <div className="flex items-center gap-3">
          <span className="text-xs text-muted-foreground tabular-nums">{`${items.length} of ${max}`}</span>
          {canManage ? (
            <Button type="button" className={BUTTON} disabled={full || add.isPending} onClick={() => setAdding(true)}>
              {add.isPending ? "Adding" : "Add products"}
            </Button>
          ) : null}
        </div>
      </div>
      {full ? <p className="text-xs text-muted-foreground">{`The clothing rail holds ${max}. Take one off to add another.`}</p> : null}
      {items.length === 0 ? (
        <div className="border border-border">
          <EmptyState
            icon={Shirt}
            title="Nothing hangs on the clothing rail yet"
            text="Add jackets, shirts or any other product, then give each its cut-out pictures."
            action={canManage ? <Button className={BUTTON} disabled={add.isPending} onClick={() => setAdding(true)}>{add.isPending ? "Adding" : "Add products"}</Button> : undefined}
          />
        </div>
      ) : (
        <>
          <RailPreview items={items} look="clothing" canMove={canManage} pending={reorder.isPending} onReorder={onReorder} />
          <SortableList
            items={items}
            getId={(i) => i.product_id}
            getLabel={(i) => i.name}
            label="Clothing rail products, in rail order"
            layout="stacked"
            pending={reorder.isPending}
            readOnly={!canManage}
            draggable
            dragLimit={max + 1}
            onReorder={onReorder}
            renderItem={(i) => <ClothingRow item={i} canManage={canManage} onPictures={onPictures} onRemove={onRemove} />}
          />
        </>
      )}
      <AddProductsDialog
        open={adding}
        onOpenChange={setAdding}
        exclude={items.map((i) => i.product_id)}
        title="Add to the clothing rail"
        description="Tick the products to hang on the clothing rail. They go at the end, in the order you tick them."
        alreadyText="Already on the clothing rail"
        side="men"
        max={max}
        onPick={(ids) => {
          onProblem(null);
          add.mutate(ids, {
            onSuccess: () => onNotice(ids.length > 1 ? `${ids.length} products are on the clothing rail.` : "The product is on the clothing rail."),
            onError: (e) => onProblem(`That did not save. ${errorMessage(e)}`),
          });
        }}
      />
      {picturing ? <RailPicturesDialog key={picturing.product_id} item={picturing} open onOpenChange={(o) => !o && setPicturingId(null)} onSaved={onNotice} /> : null}
    </section>
  );
}
