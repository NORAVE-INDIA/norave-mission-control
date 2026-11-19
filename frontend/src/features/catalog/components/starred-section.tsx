"use client";

import { Star } from "lucide-react";
import Link from "next/link";
import { memo, useCallback, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { EmptyState } from "@/components/shared/empty-state";
import { SortableList } from "@/components/shared/sortable-list";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useReorderTrending, useStar, useStarMany, type TrendingItem } from "../api/trending";
import { AddProductsDialog } from "./add-products-dialog";
import { ProductThumb } from "./product-row-parts";
import { RailPreview } from "./rail-preview";

const BUTTON = "h-11 px-4 sm:h-9";

type RowProps = { item: TrendingItem; canManage: boolean; onUnstar: (item: TrendingItem) => void };

const StarredRow = memo(function StarredRow({ item, canManage, onUnstar }: RowProps) {
  return (
    <div className={cn("flex min-w-0 items-center gap-3", !item.on_store && "opacity-60")}>
      <ProductThumb url={item.image_url} />
      <div className="min-w-0 flex-1">
        <Link href={`/products/${item.product_id}`} className="flex min-h-11 flex-col justify-center truncate text-sm font-medium text-foreground underline-offset-4 hover:underline focus-visible:underline">
          {item.name}
          <span className="truncate text-xs font-normal text-muted-foreground">{item.starred_by_name ? `Starred by ${item.starred_by_name}` : "Starred"}</span>
        </Link>
      </div>
      {item.on_store ? null : <Badge variant="outline">Not on the store</Badge>}
      {canManage ? (
        <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Unstar ${item.name}`} onClick={() => onUnstar(item)}>
          Unstar
        </Button>
      ) : null}
    </div>
  );
});

type Props = { items: TrendingItem[]; max: number; canManage: boolean; onNotice: (msg: string) => void; onProblem: (msg: string | null) => void };

/**
 * The hanging rail's starred products, in rail order, built like the clothing rail: the rail as it hangs, add any
 * product (adding stars it), drag along the rod or in the list, or unstar. Starring from Products still works too.
 */
export function StarredSection({ items, max, canManage, onNotice, onProblem }: Props) {
  const add = useStarMany();
  const star = useStar();
  const reorder = useReorderTrending();
  const [adding, setAdding] = useState(false);

  const onReorder = (ids: string[]) => {
    onProblem(null);
    reorder.mutate(ids, { onError: (e) => onProblem(e instanceof ApiError && e.code === "STALE_ORDER" ? e.message : `The order was not saved. ${errorMessage(e)}`) });
  };
  const onUnstar = useCallback(
    (item: TrendingItem) => {
      onProblem(null);
      star.mutate(
        { id: item.product_id, name: item.name, star: false },
        { onSuccess: () => onNotice(`${item.name} is off the trending rail.`), onError: (e) => onProblem(`That did not save. ${errorMessage(e)}`) },
      );
    },
    [star, onNotice, onProblem],
  );
  const full = items.length >= max;

  return (
    <section aria-labelledby="starred-heading" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h2 id="starred-heading" className="flex items-center gap-2 font-display text-lg text-foreground">
          <TitleIcon icon={Star} />
          On the hanging rail
        </h2>
        <div className="flex items-center gap-3">
          <span className="text-xs text-muted-foreground tabular-nums">{`${items.length} of ${max}`}</span>
          {canManage ? (
            <Button type="button" className={BUTTON} disabled={full || add.isPending} onClick={() => setAdding(true)}>
              {add.isPending ? "Adding" : "Add products"}
            </Button>
          ) : null}
        </div>
      </div>
      {full ? <p className="text-xs text-muted-foreground">{`The rail holds ${max}. Unstar one to add another.`}</p> : null}
      {items.length === 0 ? (
        <div className="border border-border">
          <EmptyState
            icon={Star}
            title="Nothing is starred yet"
            text="Add products here, or star one from the Products list or its editor, and it hangs on the rail."
            action={canManage ? <Button className={BUTTON} disabled={add.isPending} onClick={() => setAdding(true)}>{add.isPending ? "Adding" : "Add products"}</Button> : undefined}
          />
        </div>
      ) : (
        <>
          <RailPreview items={items} canMove={canManage} pending={reorder.isPending} onReorder={onReorder} />
          <SortableList
            items={items}
            getId={(i) => i.product_id}
            getLabel={(i) => i.name}
            label="Starred products, in rail order"
            pending={reorder.isPending}
            readOnly={!canManage}
            draggable
            dragLimit={max + 1}
            onReorder={onReorder}
            renderItem={(i) => <StarredRow item={i} canManage={canManage} onUnstar={onUnstar} />}
          />
        </>
      )}
      <AddProductsDialog
        open={adding}
        onOpenChange={setAdding}
        exclude={items.map((i) => i.product_id)}
        title="Add to the hanging rail"
        description="Tick the products to star for the hanging rail. They go at the end, in the order you tick them."
        alreadyText="Already on the hanging rail"
        max={max}
        onPick={(ids) => {
          onProblem(null);
          add.mutate(ids, {
            onSuccess: () => onNotice(ids.length > 1 ? `${ids.length} products are on the hanging rail.` : "The product is on the hanging rail."),
            onError: (e) => onProblem(`That did not save. ${errorMessage(e)}`),
          });
        }}
      />
    </section>
  );
}
