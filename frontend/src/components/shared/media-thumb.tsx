import { Images } from "lucide-react";

import type { MediaSummary } from "@/features/media/api/schemas";
import { formatDateIst } from "@/lib/format";
import { cn } from "@/lib/utils";

/** The thumbnail is 320 px wide, so the height attribute follows the image's own shape. */
function thumbHeight(item: MediaSummary): number {
  return item.width && item.height ? Math.max(1, Math.round((320 * item.height) / item.width)) : 320;
}

/**
 * The look of one library image: a square thumbnail and its description underneath.
 * Two children (the picture box and the caption) meant to sit inside a button with the
 * `group` class, so the library grid and the media picker look the same. `overlay` sits on the picture.
 */
export function MediaThumb({ item, trash = false, overlay }: { item: MediaSummary; trash?: boolean; overlay?: React.ReactNode }) {
  return (
    <>
      <div className="relative aspect-square w-full overflow-hidden bg-surface-strong ring-1 ring-border transition-shadow duration-200 group-hover:ring-border-strong">
        {item.thumb_url ? (
          // Served from the media bucket, already resized.
          // eslint-disable-next-line @next/next/no-img-element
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
        {overlay}
      </div>
      <span className="flex flex-col gap-0.5">
        <span className="line-clamp-2 text-xs leading-snug text-foreground text-pretty">{item.alt_text}</span>
        {trash && item.deleted_at ? <span className="text-[0.7rem] text-muted-foreground">Deleted {formatDateIst(new Date(item.deleted_at))}</span> : null}
      </span>
    </>
  );
}
