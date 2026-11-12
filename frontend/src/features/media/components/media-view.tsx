"use client";

import { Images, Plus } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { FileDropOverlay } from "@/components/shared/file-drop-overlay";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";

import { useMediaList } from "../api/hooks";
import { ACCEPT, imageCount } from "../lib/files";
import { MEDIA_SIZES, hasSearch, parseFilters, toSearch, type MediaFilters } from "../lib/filters";
import { useUploads } from "../lib/use-uploads";
import { DescribeDialog } from "./describe-dialog";
import { MediaGrid, MediaGridSkeleton } from "./media-grid";
import { MediaSheet } from "./media-sheet";
import { MediaToolbar } from "./media-toolbar";

const RETRY = "h-11 px-4 sm:h-9";

/** The media library. The address holds the page, size, search, sort, tab and the open image. */
export function MediaView() {
  const { can } = useSession();
  const canManage = can("media.manage");
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const filters = parseFilters(params);
  const list = useMediaList(filters, can("media.view"));
  const [notice, showNotice] = useTransientMessage(5000);
  const input = useRef<HTMLInputElement>(null);

  const uploads = useUploads(
    useCallback((n: number) => showNotice(`${imageCount(n)} added to the library.`), [showNotice]),
    showNotice,
  );
  const { add, clear, summary } = uploads;

  // Once every image is added, close the dialog after a short moment so the ticks are seen.
  useEffect(() => {
    if (summary.total === 0 || summary.done !== summary.total) return;
    const t = setTimeout(clear, 900);
    return () => clearTimeout(t);
  }, [summary.total, summary.done, clear]);

  // Keep the last opened image while the panel slides away.
  const [shown, setShown] = useState(filters.asset);
  if (filters.asset && filters.asset !== shown) setShown(filters.asset);

  const go = useCallback(
    (next: MediaFilters) => {
      const q = toSearch(next);
      router.replace(q ? `${pathname}?${q}` : pathname, { scroll: false });
    },
    [router, pathname],
  );
  const now = () => parseFilters(new URLSearchParams(window.location.search));
  // Changing the search, sort or tab goes back to page one.
  const change = useCallback((patch: Partial<MediaFilters>) => go({ ...now(), page: 1, ...patch }), [go]);
  const open = useCallback((id: string) => go({ ...now(), asset: id }), [go]);
  const close = useCallback(() => go({ ...now(), asset: "" }), [go]);

  const pick = useCallback(() => input.current?.click(), []);
  const onPicked = (e: React.ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(e.target.files ?? []);
    e.target.value = "";
    if (files.length > 0) add(files);
  };

  const data = list.data;
  const trash = filters.view === "trash";
  const pastEnd = data !== undefined && data.total > 0 && data.items.length === 0 && filters.page > 1;
  const uploadAction = canManage ? (
    <Button className={RETRY} onClick={pick}>
      <Plus aria-hidden strokeWidth={1.5} />
      Upload images
    </Button>
  ) : undefined;

  return (
    <>
      <PageHeader
        title="Media"
        description="Every photo the store can use. Upload once, then pick it wherever it is needed."
        action={canManage ? <div className="hidden sm:block">{uploadAction}</div> : undefined}
      />
      <input ref={input} type="file" multiple accept={ACCEPT} className="sr-only" tabIndex={-1} aria-hidden onChange={onPicked} />
      <MediaToolbar filters={filters} onChange={change} />
      <div role="status" aria-live="polite" className="mb-3 min-h-5 text-sm text-foreground">
        {notice}
      </div>

      {list.isPending ? (
        <MediaGridSkeleton tiles={filters.size > 24 ? 24 : 12} />
      ) : list.isError && !data ? (
        <EmptyState
          icon={Images}
          title="The library did not load"
          text={errorMessage(list.error)}
          action={
            <Button variant="outline" className={RETRY} onClick={() => void list.refetch()}>
              Try again
            </Button>
          }
        />
      ) : data && data.items.length === 0 ? (
        pastEnd ? (
          <EmptyState
            icon={Images}
            title="That page is past the end"
            action={
              <Button variant="outline" className={RETRY} onClick={() => go({ ...filters, page: 1 })}>
                Go to the first page
              </Button>
            }
          />
        ) : hasSearch(filters) ? (
          <EmptyState
            icon={Images}
            title="No images match"
            text={`Nothing found for "${filters.q}". Try a different word.`}
            action={
              <Button variant="outline" className={RETRY} onClick={() => change({ q: "" })}>
                Clear search
              </Button>
            }
          />
        ) : trash ? (
          <EmptyState icon={Images} title="Trash is empty" text="Deleted images wait here so you can bring them back." />
        ) : (
          <EmptyState
            icon={Images}
            title="Your library is empty"
            text={canManage ? "Add your first photo. You can also drag photos onto this page." : "Photos added by the team will appear here."}
            action={uploadAction}
          />
        )
      ) : data ? (
        <>
          <MediaGrid items={data.items} trash={trash} onOpen={open} busy={list.isFetching} />
          <div className="mt-8 border border-border">
            <Pagination page={filters.page} size={filters.size} total={data.total} sizes={MEDIA_SIZES} onPageChange={(page) => go({ ...filters, page })} onSizeChange={(size) => go({ ...filters, size, page: 1 })} />
          </div>
        </>
      ) : null}

      {canManage && !trash ? (
        <Button
          size="icon-lg"
          aria-label="Upload images"
          onClick={pick}
          className="fixed right-4 bottom-[max(1rem,env(safe-area-inset-bottom))] z-30 size-14 rounded-full shadow-lg sm:hidden"
        >
          <Plus aria-hidden strokeWidth={1.5} className="size-6" />
        </Button>
      ) : null}

      <FileDropOverlay enabled={canManage} onFiles={add} title="Drop photos to add them" text="JPEG, PNG or WebP, up to 15 MB each." />
      <DescribeDialog items={uploads.items} summary={summary} onAlt={uploads.setAlt} onRemove={uploads.remove} onSave={() => void uploads.saveAll()} onClose={clear} />
      <MediaSheet id={shown} open={filters.asset !== ""} canManage={canManage} onClose={close} onNotice={showNotice} />
    </>
  );
}
