"use client";

import { Check, Images, Plus } from "lucide-react";
import { memo, useCallback, useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useMediaList } from "@/features/media/api/hooks";
import type { MediaSummary } from "@/features/media/api/schemas";
import { DescribeDialog } from "@/features/media/components/describe-dialog";
import { ACCEPT, imageCount } from "@/features/media/lib/files";
import { useUploads } from "@/features/media/lib/use-uploads";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { cn } from "@/lib/utils";

import { DebouncedSearch } from "./debounced-search";
import { EmptyState, LoadFailed } from "./empty-state";
import { MediaThumb } from "./media-thumb";
import { Pagination } from "./pagination";

const SIZES = [24, 48] as const;
const GRID = "grid grid-cols-2 gap-x-2.5 gap-y-4 sm:grid-cols-3 lg:grid-cols-4";

type PickerProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  /** True lets the person pick several images, up to `max`. */
  multiple?: boolean;
  /** The most that can be picked now. For a product that is 10 minus the images it already has. */
  max?: number;
  /** Images already in use here. They show as added and cannot be picked again. */
  exclude?: readonly string[];
  confirmLabel?: string;
  /** Asset ids in the order they were picked. */
  /** `alt` is the first photograph's description in the library, empty when it has none or is no longer in view. */
  onPick: (assetIds: string[], alt: string) => void;
};

type TileProps = { item: MediaSummary; order: number; added: boolean; blocked: boolean; onToggle: (id: string) => void };

const PickTile = memo(function PickTile({ item, order, added, blocked, onToggle }: TileProps) {
  const selected = order > 0;
  return (
    <li>
      <button
        type="button"
        aria-pressed={selected}
        disabled={added || (blocked && !selected)}
        onClick={() => onToggle(item.id)}
        className="group flex w-full cursor-pointer flex-col gap-2 text-left outline-none focus-visible:[&>div]:ring-2 focus-visible:[&>div]:ring-ring focus-visible:[&>div]:ring-offset-2 focus-visible:[&>div]:ring-offset-background disabled:cursor-not-allowed disabled:opacity-50"
      >
        <MediaThumb
          item={item}
          overlay={
            selected || added ? (
              <span className={cn("absolute top-1.5 right-1.5 flex h-6 min-w-6 items-center justify-center gap-1 px-1.5 text-xs font-medium", selected ? "bg-foreground text-background" : "bg-background/90 text-foreground")}>
                {selected ? <Check aria-hidden strokeWidth={2} className="size-3.5" /> : null}
                {selected ? order : "Added"}
              </span>
            ) : null
          }
        />
      </button>
    </li>
  );
});

function PickerSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className={GRID}>
      {Array.from({ length: 8 }, (_, i) => (
        <div key={i} className="flex flex-col gap-2">
          <Skeleton className="aspect-square w-full" />
          <Skeleton className={cn("h-3", skeletonWidth(i))} />
        </div>
      ))}
    </div>
  );
}

/** What is inside the dialog. Mounted only while open, so every opening starts with nothing picked. */
function PickerBody({ multiple, max, exclude, confirmLabel, onPick, onClose }: Omit<PickerProps, "open" | "onOpenChange" | "title"> & { onClose: () => void }) {
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [size, setSize] = useState<(typeof SIZES)[number]>(24);
  const [picked, setPicked] = useState<string[]>([]);
  const input = useRef<HTMLInputElement>(null);
  const [notice, showNotice] = useTransientMessage(5000);
  const list = useMediaList({ page, size, q, sort: "newest", view: "library", asset: "" }, true);
  const uploads = useUploads(
    useCallback((n: number) => showNotice(`${imageCount(n)} added to the library.`), [showNotice]),
    showNotice,
  );
  const { clear, summary, add } = uploads;
  useEffect(() => {
    if (summary.total === 0 || summary.done !== summary.total) return;
    const t = setTimeout(clear, 900);
    return () => clearTimeout(t);
  }, [summary.total, summary.done, clear]);

  const limit = multiple ? (max ?? 10) : 1;
  const toggle = useCallback(
    (id: string) =>
      setPicked((now) => {
        if (now.includes(id)) return now.filter((x) => x !== id);
        return limit === 1 ? [id] : now.length >= limit ? now : [...now, id];
      }),
    [limit],
  );
  const used = new Set(exclude ?? []);
  const data = list.data;

  return (
    <>
      <div className="flex flex-col gap-3 border-b border-border p-4 sm:flex-row sm:items-center sm:px-5">
        <DebouncedSearch
          value={q}
          onCommit={(v) => {
            setQ(v);
            setPage(1);
          }}
          label="Search images by name or description"
          placeholder="Search by name or description"
          className="flex-1"
        />
        <input ref={input} type="file" multiple accept={ACCEPT} className="sr-only" tabIndex={-1} aria-hidden onChange={(e) => {
          const files = Array.from(e.target.files ?? []);
          e.target.value = "";
          if (files.length > 0) add(files);
        }} />
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => input.current?.click()}>
          <Plus aria-hidden strokeWidth={1.5} />
          Upload new
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-4 sm:px-5">
        {list.isPending ? (
          <PickerSkeleton />
        ) : list.isError && !data ? (
          <LoadFailed icon={Images} title="The library did not load" error={list.error} onRetry={() => void list.refetch()} />
        ) : data && data.items.length === 0 ? (
          q ? (
            <EmptyState icon={Images} title="No images match" text={`Nothing found for "${q}".`} />
          ) : (
            <EmptyState icon={Images} title="Your library is empty" text="Use Upload new to add the first photo." />
          )
        ) : data ? (
          <ul aria-label="Library images" aria-busy={list.isFetching} className={cn(GRID, "transition-opacity duration-200", list.isFetching && "opacity-60")}>
            {data.items.map((item) => (
              <PickTile key={item.id} item={item} order={picked.indexOf(item.id) + 1} added={used.has(item.id)} blocked={picked.length >= limit && limit > 1} onToggle={toggle} />
            ))}
          </ul>
        ) : null}
      </div>
      {data && data.total > size ? (
        <Pagination page={page} size={size} total={data.total} sizes={SIZES} onPageChange={setPage} onSizeChange={(s) => { setSize(s); setPage(1); }} />
      ) : null}
      <footer className="flex flex-col gap-3 border-t border-border bg-background p-4 pb-[max(1rem,env(safe-area-inset-bottom))] sm:flex-row sm:items-center sm:justify-between sm:px-5">
        <p role="status" aria-live="polite" className="min-h-4 text-xs text-muted-foreground tabular-nums">
          {notice ?? (multiple ? `${picked.length} of ${limit} picked` : picked.length ? "1 picked" : "")}
        </p>
        <div className="flex flex-col-reverse gap-2 sm:flex-row">
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={onClose}>
            Cancel
          </Button>
          <Button type="button" className="h-11 px-4 sm:h-9" disabled={picked.length === 0} onClick={() => { onPick(picked, data?.items.find((i) => i.id === picked[0])?.alt_text ?? ""); onClose(); }}>
            {confirmLabel ?? (multiple ? "Add images" : "Use this image")}
          </Button>
        </div>
      </footer>
      <DescribeDialog items={uploads.items} summary={summary} onAlt={uploads.setAlt} onRemove={uploads.remove} onSave={() => void uploads.saveAll()} onClose={clear} />
    </>
  );
}

/**
 * A dialog over the media library: search, a grid of ready images, one or several picked,
 * and Upload new for a photo that is not there yet. Hands back asset ids in the order picked.
 */
export function MediaPicker({ open, onOpenChange, title, ...rest }: PickerProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="top-auto bottom-0 left-0 flex max-h-[92dvh] w-full max-w-full translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-b-none p-0 max-sm:data-closed:slide-out-to-bottom-8 max-sm:data-open:slide-in-from-bottom-8 sm:top-1/2 sm:bottom-auto sm:left-1/2 sm:h-[min(44rem,calc(100dvh-4rem))] sm:max-w-3xl sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-xl"
      >
        <header className="border-b border-border px-4 py-3 sm:px-5">
          <DialogTitle className="font-display text-lg leading-snug">{title}</DialogTitle>
          <DialogDescription>Pick from the library, or upload a new photo.</DialogDescription>
        </header>
        {open ? <PickerBody {...rest} onClose={() => onOpenChange(false)} /> : null}
      </DialogContent>
    </Dialog>
  );
}
