"use client";

import { Reorder, useReducedMotion } from "motion/react";
import { useState } from "react";

import { orderToCommit } from "@/components/shared/sortable-list";
import { cn } from "@/lib/utils";

import type { RailPictures } from "../api/trending";
import { ProductThumb } from "./product-row-parts";

/** The whole order after the pieces shown on the rail were moved. Pieces the rail does not show (not on the store) keep their places. */
export function withShownOrder(all: readonly string[], shown: readonly string[]): string[] {
  const moved = new Set(shown);
  let n = 0;
  return all.map((id) => (moved.has(id) ? shown[n++] : id));
}

/** What the rail picture needs of a piece. Clothing rail pieces also bring their cut-outs and what they hang from. */
export type RailPiece = { product_id: string; image_url: string | null; on_store: boolean; pictures?: RailPictures };

type Look = "hanging" | "clothing";

type PieceProps = { item: RailPiece; look: Look; tilt: number; canMove: boolean; still: boolean; onDragEnd: () => void };

/** What a clothing piece hangs from, drawn small: a hanger's shoulders or a leather strap. A photo hangs from a hook. */
function Hanger({ hang }: { hang: RailPictures["hang"] }) {
  if (hang === "hanger") return <span className="-mb-px h-2 w-3/4 rounded-t-full border-x border-t border-muted-foreground" />;
  if (hang === "strap") return <span className="h-3 w-1.5 rounded-b-sm bg-muted-foreground/70" />;
  return null;
}

/** One piece hanging from the rail. Picked up it straightens and lifts off; dropped it settles back. */
function Piece({ item, look, tilt, canMove, still, onDragEnd }: PieceProps) {
  const cutOut = look === "clothing" ? item.pictures?.front?.thumb_url : null;
  return (
    <Reorder.Item
      as="li"
      value={item.product_id}
      dragListener={canMove}
      onDragEnd={onDragEnd}
      initial={false}
      animate={{ rotate: tilt }}
      whileDrag={still ? undefined : { rotate: 0, scale: 1.08, y: -6 }}
      transition={still ? { duration: 0 } : { type: "spring", duration: 0.3, bounce: 0.1 }}
      className={cn("relative flex max-w-14 min-w-0 flex-1 basis-0 flex-col items-center", canMove && "cursor-grab touch-pan-y active:cursor-grabbing")}
    >
      <span className="h-3 w-px bg-muted-foreground" />
      {look === "clothing" ? <Hanger hang={item.pictures?.hang ?? "strap"} /> : null}
      <div className="w-full [&_img]:pointer-events-none">
        {cutOut ? (
          // A cut-out has no background, so it shows whole and unframed.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={cutOut} alt="" className="aspect-[3/4] w-full object-contain" draggable={false} />
        ) : (
          <ProductThumb url={item.image_url} size="aspect-square w-full" />
        )}
      </div>
    </Reorder.Item>
  );
}

type Props = { items: readonly RailPiece[]; look?: Look; canMove: boolean; pending: boolean; onReorder: (ids: string[]) => void };

/**
 * The rail as the home page hangs it: a rod with the starred pieces on the store, in order. Someone who may change
 * the rail drags a piece along the rod to a new place; the order saves on drop and the Starred list follows at once.
 * The list below stays the way to reorder with a keyboard or a screen reader, so this picture is hidden from them.
 */
export function RailPreview({ items, look = "hanging", canMove, pending, onReorder }: Props) {
  const still = useReducedMotion() ?? false;
  const onRail = items.filter((i) => i.on_store);
  const ids = onRail.map((i) => i.product_id);
  // While a piece is dragged the order shown is kept here, and saved once, on drop.
  const [shown, setShown] = useState<string[] | null>(null);
  const movable = canMove && !pending && onRail.length > 1;
  // Keep the dropped order on screen until the saved order arrives (or the save ends), so the piece never flashes back.
  const savedKey = ids.join(" ");
  const [seen, setSeen] = useState({ savedKey, pending });
  if (seen.savedKey !== savedKey || seen.pending !== pending) {
    if (seen.savedKey !== savedKey || (seen.pending && !pending)) setShown(null);
    setSeen({ savedKey, pending });
  }
  const drop = () => {
    const next = orderToCommit(shown, ids);
    if (!next || pending) setShown(null);
    else onReorder(withShownOrder(items.map((i) => i.product_id), next));
  };
  const ordered = shown ? shown.map((id) => onRail[ids.indexOf(id)]).filter((i): i is RailPiece => i !== undefined) : onRail;
  return (
    <div className="border border-border bg-surface px-4 pt-5 pb-4">
      <div aria-hidden>
        <div className={look === "clothing" ? "h-1 rounded-full bg-muted-foreground" : "h-1.5 rounded-full bg-foreground"} />
        <Reorder.Group as="ul" axis="x" values={shown ?? ids} onReorder={setShown} className="-mt-0.5 flex justify-center gap-1.5 sm:gap-3">
          {ordered.map((i, n) => (
            <Piece key={i.product_id} item={i} look={look} tilt={look === "clothing" ? 0 : n % 2 ? -3 : 2} canMove={movable} still={still} onDragEnd={drop} />
          ))}
        </Reorder.Group>
      </div>
      <p className="mt-3 text-center text-xs text-muted-foreground">
        {onRail.length === 0 ? "Nothing hangs on the rail yet" : pending ? "Saving the new order" : movable ? `${onRail.length} on the rail. Drag a piece along the rod to move it.` : `${onRail.length} on the rail`}
      </p>
    </div>
  );
}
