"use client";

import { LayoutGroup, motion, useReducedMotion } from "motion/react";
import { memo } from "react";
import { Package } from "lucide-react";

import { Skeleton } from "@/components/ui/skeleton";
import { ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

export type MosaicTile = {
  key: string;
  label: string;
  image?: string | null;
  /** The ranked number in words, for example "50" or "1m 20s". */
  value: string;
  /** The words after it, for example "opened". */
  unit: string;
  /** The rest of the path in one quiet line. */
  line?: string;
  /** Said instead of the number, for example "No pieces yet". */
  empty?: string;
};

const two = (n: number) => String(n).padStart(2, "0");

// The leader takes four cells and the next two take two, on the first page only.
function span(index: number, lead: boolean): string {
  if (!lead) return "";
  if (index === 0) return "col-span-2 row-span-2";
  return index < 3 ? "col-span-2" : "";
}

const Tile = memo(function Tile({ tile, rank, index, lead }: { tile: MosaicTile; rank: number; index: number; lead: boolean }) {
  const reduce = useReducedMotion();
  const big = lead && index === 0;
  return (
    <motion.li
      layout={reduce ? false : "position"}
      initial={reduce ? false : { opacity: 0, y: 8 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.5, ease, delay: reduce ? 0 : index * 0.05 }}
      className={cn("group relative overflow-hidden bg-surface-strong", span(index, lead))}
    >
      {tile.image ? (
        // Served from the media bucket, already resized.
        // eslint-disable-next-line @next/next/no-img-element
        <img src={tile.image} alt="" width={320} height={320} loading="lazy" decoding="async" className="absolute inset-0 size-full object-cover transition-transform duration-500 ease-out group-hover:scale-[1.04] motion-reduce:transition-none" />
      ) : (
        <Package aria-hidden strokeWidth={1.25} className="absolute right-3 top-3 size-5 text-muted-foreground sm:right-4 sm:top-4" />
      )}
      <div className={cn("absolute inset-0 flex flex-col justify-between p-3 sm:p-4", tile.image ? "bg-gradient-to-t from-photo-shade via-photo-shade/20 to-photo-shade/30 text-photo-text" : "text-foreground")}>
        <span className="font-display text-sm tabular-nums">{two(rank)}</span>
        <div className="grid min-w-0 gap-1">
          <span className={cn("line-clamp-2 font-display leading-tight", big ? "text-base sm:text-lg" : "text-sm")}>{tile.label}</span>
          {tile.empty ? (
            <span className="text-xs">{tile.empty}</span>
          ) : (
            <span className="flex items-baseline gap-2">
              <span className={cn("font-display leading-none tabular-nums", big ? "text-4xl" : "text-2xl")}>{tile.value}</span>
              <span className="tracking-label text-[0.7rem] uppercase opacity-85">{tile.unit}</span>
            </span>
          )}
          {tile.line && !tile.empty ? <span title={tile.line} className="hidden truncate text-[0.7rem] uppercase tracking-label opacity-85 sm:block">{tile.line}</span> : null}
        </div>
      </div>
    </motion.li>
  );
});

type MosaicProps = {
  /** Already ranked, a page at a time (at most 8 tiles). */
  tiles: MosaicTile[] | undefined;
  /** The place of the first tile in the whole ranking, from 1. */
  first?: number;
  label: string;
  className?: string;
};

/** Photo tiles in rank order, the leader biggest: products and collections on the Demand board. */
export function Mosaic({ tiles, first = 1, label, className }: MosaicProps) {
  if (!tiles) return <MosaicSkeleton className={className} />;
  const lead = first === 1;
  return (
    <LayoutGroup>
      <ol aria-label={label} className={cn("grid grid-flow-dense auto-rows-[8.5rem] grid-cols-2 gap-2 sm:auto-rows-[9.5rem] sm:grid-cols-4", className)}>
        {tiles.map((t, i) => (
          <Tile key={t.key} tile={t} rank={first + i} index={i} lead={lead} />
        ))}
      </ol>
    </LayoutGroup>
  );
}

/** The mosaic's shape while it loads. */
export function MosaicSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy aria-label="Loading" className={cn("grid auto-rows-[8.5rem] grid-cols-2 gap-2 sm:auto-rows-[9.5rem] sm:grid-cols-4", className)}>
      <Skeleton className="col-span-2 row-span-2" />
      <Skeleton className="col-span-2" />
      <Skeleton className="col-span-2" />
      <Skeleton />
      <Skeleton />
    </div>
  );
}
