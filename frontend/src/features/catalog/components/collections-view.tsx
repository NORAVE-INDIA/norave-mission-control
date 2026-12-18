"use client";

import { Layers, Plus, SearchX } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { memo, useCallback, useState } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { PublishStatus } from "@/components/shared/publish-status";
import { SortableList } from "@/components/shared/sortable-list";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useCollections, useReorderCollections, useRestoreCollection, type CollectionView } from "../api/collection-hooks";
import type { CollectionSummary } from "../api/collection-schemas";
import { liveCountLine } from "../lib/live-count";
import { NewCollectionDialog } from "./new-collection-dialog";
import { RestoreDialog } from "./restore-dialog";
import { ProductThumb } from "./product-row-parts";

const BUTTON = "h-11 px-4 sm:h-9";

function parse(params: { get(name: string): string | null }): { view: CollectionView; q: string } {
  return { view: params.get("view") === "trash" ? "trash" : "live", q: (params.get("q") ?? "").trim().slice(0, 100) };
}

type RowProps = { item: CollectionSummary; onRestore?: (c: CollectionSummary) => void };

const CollectionRow = memo(function CollectionRow({ item, onRestore }: RowProps) {
  return (
    <div className="flex min-w-0 items-center gap-3">
      <ProductThumb url={item.cover_thumb_url} />
      {/* On a phone the state sits under the name, so the name keeps the width. */}
      <div className="flex min-w-0 flex-1 flex-col items-start gap-1 sm:flex-row sm:items-center sm:gap-3">
        <Link href={`/collections/${item.id}`} className="flex min-h-11 w-full min-w-0 flex-col justify-center truncate text-sm font-medium text-foreground underline-offset-4 hover:underline focus-visible:underline sm:flex-1">
          {item.name}
          <span className="truncate text-xs font-normal text-muted-foreground">{liveCountLine(item.product_count, item.live_count)}</span>
        </Link>
        {item.deleted_at ? null : <PublishStatus status={item.status} hasChanges={item.has_unpublished_changes} className="shrink-0" />}
      </div>
      {onRestore && item.deleted_at ? (
        <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" onClick={() => onRestore(item)}>
          Restore
        </Button>
      ) : null}
    </div>
  );
});

export function CollectionsSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="divide-y divide-border border border-border">
      {Array.from({ length: 5 }, (_, i) => (
        <div key={i} className="flex items-center gap-3 px-4 py-3">
          <Skeleton className="size-12 shrink-0" />
          <div className="flex flex-1 flex-col gap-2">
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
            <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
          </div>
        </div>
      ))}
    </div>
  );
}

/** The collections, in the order the store shows them. Order changes with Move buttons and saves at once. */
export function CollectionsView() {
  const { can } = useSession();
  const canManage = can("catalog.manage");
  const router = useRouter();
  const pathname = usePathname();
  const { view, q } = parse(useSearchParams());
  const list = useCollections(view, q, can("catalog.view"));
  const reorder = useReorderCollections(view, q);
  const restore = useRestoreCollection();
  const [creating, setCreating] = useState(false);
  const [notice, showNotice] = useTransientMessage(5000);
  const [problem, setProblem] = useState<string | null>(null);
  const [restoring, setRestoring] = useState<{ id: string; name: string } | null>(null);

  const go = useCallback(
    (next: { view?: CollectionView; q?: string }) => {
      const p = new URLSearchParams(window.location.search);
      for (const [k, v] of Object.entries(next)) {
        if (v && v !== "live") p.set(k, v);
        else p.delete(k);
      }
      const s = p.toString();
      router.replace(s ? `${pathname}?${s}` : pathname, { scroll: false });
    },
    [router, pathname],
  );

  const onReorder = (ids: string[]) => {
    setProblem(null);
    reorder.mutate(ids, {
      onError: (e) => setProblem(e instanceof ApiError && e.code === "STALE_ORDER" ? e.message : `The order was not saved. ${errorMessage(e)}`),
    });
  };
  const onRestore = useCallback((c: CollectionSummary) => setRestoring({ id: c.id, name: c.name }), []);

  const data = list.data;
  const newButton = canManage ? (
    <Button className={cn(BUTTON, "w-full sm:w-auto")} onClick={() => setCreating(true)}>
      <Plus aria-hidden strokeWidth={1.5} />
      New collection
    </Button>
  ) : undefined;
  const canReorder = canManage && view === "live" && q === "";

  return (
    <>
      <PageHeader title="Collections" description="Groups of products, in the order the store shows them." action={newButton} />
      <div className="mb-5 flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
        <Tabs value={view} onValueChange={(v) => go({ view: v as CollectionView })}>
          <TabsList aria-label="Collections or trash">
            <TabsTab value="live">Collections</TabsTab>
            <TabsTab value="trash">Trash</TabsTab>
          </TabsList>
        </Tabs>
        <DebouncedSearch value={q} onCommit={(v) => go({ q: v })} label="Search collections by name" placeholder="Search by name" className="lg:w-80" />
      </div>
      <p role="status" aria-live="polite" className={notice || problem ? cn("mb-4 border px-4 py-3 text-sm", problem ? "border-danger text-danger" : "border-border bg-surface text-foreground") : "sr-only"}>
        {problem ?? notice}
      </p>

      {list.isPending ? (
        <CollectionsSkeleton />
      ) : list.isError && !data ? (
        <div className="border border-border">
          <EmptyState icon={Layers} title="The collections did not load" text={errorMessage(list.error)} action={<Button variant="outline" className={BUTTON} onClick={() => void list.refetch()}>Try again</Button>} />
        </div>
      ) : data && data.items.length === 0 ? (
        <div className="border border-border">
          {q ? (
            <EmptyState icon={SearchX} title="No collections match" text={`Nothing found for "${q}".`} action={<Button variant="outline" className={BUTTON} onClick={() => go({ q: "" })}>Clear search</Button>} />
          ) : view === "trash" ? (
            <EmptyState icon={Layers} title="Trash is empty" text="Deleted collections wait here so you can bring them back." />
          ) : (
            <EmptyState icon={Layers} title="No collections yet" text={canManage ? "Make the first collection to group products." : "Ask an owner, admin or editor to add the first collection."} action={newButton} />
          )}
        </div>
      ) : data ? (
        <>
          <SortableList items={data.items} getId={(c) => c.id} getLabel={(c) => c.name} label={view === "trash" ? "Deleted collections" : "Collections, in display order"} pending={reorder.isPending} readOnly={!canReorder} onReorder={onReorder} renderItem={(c) => <CollectionRow item={c} onRestore={canManage ? onRestore : undefined} />} />
          {view === "live" && canManage && q !== "" ? <p className="mt-3 text-xs text-muted-foreground">Clear the search to change the order.</p> : null}
        </>
      ) : null}
      <NewCollectionDialog open={creating} onOpenChange={setCreating} />
      <RestoreDialog target={restoring} noun="collection" run={(id, slug) => restore.mutateAsync({ id, slug })} onClose={() => setRestoring(null)} onRestored={(c) => showNotice(`${c.name} is back as a draft.`)} />
    </>
  );
}
