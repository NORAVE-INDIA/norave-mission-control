"use client";

import { memo } from "react";

import { MediaThumb } from "@/components/shared/media-thumb";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import type { MediaSummary } from "../api/schemas";

const GRID = "grid grid-cols-2 gap-x-2.5 gap-y-5 sm:grid-cols-3 sm:gap-x-3 lg:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6";

type TileProps = { item: MediaSummary; trash: boolean; onOpen: (id: string) => void };

/** One image: a square thumbnail, its description and where it is used. */
export const MediaTile = memo(function MediaTile({ item, trash, onOpen }: TileProps) {
  const used = item.usage_count > 0;
  return (
    <li>
      <button
        type="button"
        onClick={() => onOpen(item.id)}
        className="group flex w-full cursor-pointer flex-col gap-2 text-left outline-none focus-visible:[&>div]:ring-2 focus-visible:[&>div]:ring-ring focus-visible:[&>div]:ring-offset-2 focus-visible:[&>div]:ring-offset-background"
      >
        <MediaThumb
          item={item}
          trash={trash}
          overlay={
            used && !trash ? (
              <span className="absolute bottom-1.5 left-1.5 bg-background/90 px-1.5 py-0.5 text-[0.7rem] font-medium text-foreground backdrop-blur-sm">
                Used in {item.usage_count}
              </span>
            ) : null
          }
        />
      </button>
    </li>
  );
});

export function MediaGrid({ items, trash, onOpen, busy }: { items: MediaSummary[]; trash: boolean; onOpen: (id: string) => void; busy: boolean }) {
  return (
    <ul aria-label={trash ? "Deleted images" : "Images"} aria-busy={busy} className={cn(GRID, "transition-opacity duration-200", busy && "opacity-60")}>
      {items.map((item) => (
        <MediaTile key={item.id} item={item} trash={trash} onOpen={onOpen} />
      ))}
    </ul>
  );
}

/** Loading look of the grid: the same columns, square tiles and a caption of varied width. */
export function MediaGridSkeleton({ tiles = 12 }: { tiles?: number }) {
  return (
    <div aria-busy aria-label="Loading" className={GRID}>
      {Array.from({ length: tiles }, (_, i) => (
        <div key={i} className="flex flex-col gap-2">
          <Skeleton className="aspect-square w-full" />
          <Skeleton className={cn("h-3", skeletonWidth(i))} />
        </div>
      ))}
    </div>
  );
}
