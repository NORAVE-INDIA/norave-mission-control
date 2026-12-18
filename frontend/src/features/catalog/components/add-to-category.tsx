"use client";

import { FolderPlus } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import { RollText } from "@/components/shared/dropdown/roll-text";
import { QuickEdit } from "@/components/shared/quick-edit";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useCollection, useCollections, useSetCollectionProducts } from "../api/collection-hooks";
import type { CollectionSummary } from "../api/collection-schemas";
import { AddProductsDialog } from "./add-products-dialog";
import { CategoryAddList } from "./category-add-list";

type PickProps = { target: CollectionSummary; homeless: boolean; onClose: (notice?: string) => void };

/** Ticks many products for one category, then saves them after the ones it already holds. */
function PickProducts({ target, homeless, onClose }: PickProps) {
  const col = useCollection(target.id);
  const save = useSetCollectionProducts(target.id);
  const [open, setOpen] = useState(true);
  // Set on Add, so closing the picker while the save runs keeps this part mounted until the answer is in.
  const picked = useRef(false);
  const failed = col.isError ? `${target.name} did not open. ${errorMessage(col.error)}` : null;
  useEffect(() => {
    if (failed) onClose(failed);
  }, [failed, onClose]);
  const have = col.data?.products.map((p) => p.id) ?? [];
  const live = target.status === "active";
  return (
    <AddProductsDialog
      // Opens once the category's own list is fresh from the server (not an older copy), so what it holds is never saved over.
      open={open && col.isFetchedAfterMount && col.data !== undefined}
      onOpenChange={(o) => {
        if (o) return;
        setOpen(false);
        if (!picked.current) onClose();
      }}
      exclude={have}
      scope={homeless ? "homeless" : "all"}
      title={`Add to ${target.name}`}
      description={live ? "Tick the products to add. They show on the store once the category is published." : "Tick the products to add to this category."}
      alreadyText={`Already in ${target.name}`}
      onPick={(ids) => {
        picked.current = true;
        save.mutate([...have, ...ids], {
          onSuccess: () => {
            const n = ids.length === 1 ? "1 product" : `${ids.length} products`;
            onClose(live ? `${n} added to ${target.name}. They show on the store once ${target.name} is published.` : `${n} added to ${target.name}.`);
          },
          onError: (e) => onClose(`${target.name} did not change. ${errorMessage(e)}`),
        });
      }}
    />
  );
}

type Props = { homeless: boolean; onDone: (notice: string) => void; className?: string };

/** Products list: choose a category, then tick many products to put in it (E3a). */
export function AddToCategory({ homeless, onDone, className }: Props) {
  const [menu, setMenu] = useState(false);
  const [target, setTarget] = useState<CollectionSummary | null>(null);
  const cats = useCollections("live", "", menu);
  const items = (cats.data?.items ?? []).filter((c) => c.status !== "archived");
  const close = useCallback(
    (notice?: string) => {
      setTarget(null);
      if (notice) onDone(notice);
    },
    [onDone],
  );
  return (
    <>
      <QuickEdit
        open={menu}
        onOpenChange={setMenu}
        title="Add to a category"
        description="Choose the category, then tick the products."
        trigger={
          <Button variant="outline" disabled={target !== null} className={cn("h-11 px-4 sm:h-9", className)}>
            <FolderPlus aria-hidden strokeWidth={1.5} />
            <RollText text={target ? `Adding to ${target.name}` : "Add to a category"} direction={target ? 1 : -1} animate />
          </Button>
        }
      >
        {cats.isPending ? (
          <div aria-busy aria-label="Loading the categories" className="grid gap-3">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className={cn("h-5", skeletonWidth(i))} />
            ))}
          </div>
        ) : cats.isError ? (
          <p className="text-sm text-danger">{errorMessage(cats.error)}</p>
        ) : (
          <CategoryAddList
            items={items}
            empty="No categories yet. Make one on the Collections page."
            onAdd={(c) => {
              setMenu(false);
              setTarget(c);
            }}
          />
        )}
      </QuickEdit>
      {target ? (
        <PickProducts
          key={target.id}
          target={target}
          homeless={homeless}
          onClose={close}
        />
      ) : null}
    </>
  );
}
