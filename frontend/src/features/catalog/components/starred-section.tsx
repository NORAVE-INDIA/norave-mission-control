"use client";

import { Star } from "lucide-react";
import Link from "next/link";
import { memo, useCallback, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { EmptyState } from "@/components/shared/empty-state";
import type { Side } from "@/components/shared/side-tabs";
import { SortableList } from "@/components/shared/sortable-list";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useReorderTrending, useStar, useStarMany, type TrendingItem } from "../api/trending";
import { madeForText } from "../lib/made-for";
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
        <Link href={`/products/${item.product_id}`} className="flex min-h-11 flex-col justify-center text-sm font-medium text-foreground underline-offset-4 hover:underline focus-visible:underline">
          <span className="truncate">{item.name}</span>
          <span className="truncate text-xs font-normal text-muted-foreground">{item.wrong_side ? "On the other side now, so the store leaves it off this rail" : item.starred_by_name ? `Starred by ${item.starred_by_name}` : "Starred"}</span>
        </Link>
      </div>
      {item.wrong_side ? <Badge variant="outline">{madeForText(item.made_for)}</Badge> : item.on_store ? null : <Badge variant="outline">Not on the store</Badge>}
      {canManage ? (
        <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Unstar ${item.name}`} onClick={() => onUnstar(item)}>
          Unstar
        </Button>
      ) : null}
    </div>
  );
});

type Props = { side: Side; items: TrendingItem[]; max: number; canManage: boolean; onNotice: (msg: string) => void; onProblem: (msg: string | null) => void };

/**
 * One side's starred products, in rail order, built like the clothing rail: the rail as it hangs, add any product made
 * for that side (adding stars it), drag along the rod or in the list, or unstar. Starring from Products still works too.
 */
export function StarredSection({ side, items, max, canManage, onNotice, onProblem }: Props) {
  const add = useStarMany(side);
  const star = useStar();
  const reorder = useReorderTrending(side);
  const [adding, setAdding] = useState(false);
  const rail = side === "women" ? "women's rail" : "hanging rail";

  const onReorder = (ids: string[]) => {
    onProblem(null);
    reorder.mutate(ids, { onError: (e) => onProblem(e instanceof ApiError && e.code === "STALE_ORDER" ? e.message : `The order was not saved. ${errorMessage(e)}`) });
  };
  const onUnstar = useCallback(
    (item: TrendingItem) => {
      onProblem(null);
      star.mutate(
        { id: item.product_id, name: item.name, madeFor: item.made_for, side, star: false },
        { onSuccess: () => onNotice(`${item.name} is off the ${side === "women" ? "women's" : "trending"} rail.`), onError: (e) => onProblem(`That did not save. ${errorMessage(e)}`) },
      );
    },
    [star, side, onNotice, onProblem],
  );
  const full = items.length >= max;

  return (
    <section aria-labelledby="starred-heading" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h2 id="starred-heading" className="flex items-center gap-2 font-display text-lg text-foreground">
          <TitleIcon icon={Star} />
          {`On the ${rail}`}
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
            layout="stacked"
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
        title={`Add to the ${rail}`}
        description={`Tick the products to star for the ${rail}. They go at the end, in the order you tick them.`}
        alreadyText={`Already on the ${rail}`}
        side={side}
        max={max}
        onPick={(ids) => {
          onProblem(null);
          add.mutate(ids, {
            onSuccess: () => onNotice(ids.length > 1 ? `${ids.length} products are on the ${rail}.` : `The product is on the ${rail}.`),
            onError: (e) => onProblem(`That did not save. ${errorMessage(e)}`),
          });
        }}
      />
    </section>
  );
}
