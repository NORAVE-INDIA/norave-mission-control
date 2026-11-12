"use client";

import { Images } from "lucide-react";
import { memo } from "react";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { formatDateIst } from "@/lib/format";
import { cn } from "@/lib/utils";

import type { MediaSummary } from "../api/schemas";

const GRID = "grid grid-cols-2 gap-x-2.5 gap-y-5 sm:grid-cols-3 sm:gap-x-3 lg:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6";

/** The thumbnail is 320 px wide, so the height attribute follows the image's own shape. */
function thumbHeight(item: MediaSummary): number {
  return item.width && item.height ? Math.max(1, Math.round((320 * item.height) / item.width)) : 320;
}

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
        <div className="relative aspect-square w-full overflow-hidden bg-surface-strong ring-1 ring-border transition-shadow duration-200 group-hover:ring-border-strong">
          {item.thumb_url ? (
            // eslint-disable-next-line @next/next/no-img-element -- served from the media bucket, already resized
            <img
              src={item.thumb_url}
              alt=""
              width={320}
              height={thumbHeight(item)}
              loading="lazy"
              decoding="async"
              className={cn(
                "size-full object-cover transition-transform duration-300 ease-out group-hover:scale-[1.03] motion-reduce:transition-none motion-reduce:group-hover:scale-100",
                trash && "opacity-60 grayscale",
              )}
            />
          ) : (
            <div className="flex size-full items-center justify-center">
              <Images aria-hidden strokeWidth={1.25} className="size-6 text-muted-foreground" />
            </div>
          )}
          {used && !trash ? (
            <span className="absolute bottom-1.5 left-1.5 bg-background/90 px-1.5 py-0.5 text-[0.7rem] font-medium text-foreground backdrop-blur-sm">
              Used in {item.usage_count}
            </span>
          ) : null}
        </div>
        <span className="flex flex-col gap-0.5">
          <span className="line-clamp-2 text-xs leading-snug text-foreground text-pretty">{item.alt_text}</span>
          {trash && item.deleted_at ? <span className="text-[0.7rem] text-muted-foreground">Deleted {formatDateIst(new Date(item.deleted_at))}</span> : null}
        </span>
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
