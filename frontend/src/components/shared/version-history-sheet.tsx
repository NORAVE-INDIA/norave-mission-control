"use client";

import { RotateCcw } from "lucide-react";
import { memo, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { DiffView } from "@/components/shared/diff-view";
import { EmptyState } from "@/components/shared/empty-state";
import { Pagination } from "@/components/shared/pagination";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useDiff, useRestoreVersion, useVersions } from "@/features/publish/api/hooks";
import { versionSizes, type RestoreResult, type VersionItem } from "@/features/publish/api/schemas";
import { toggleVersion } from "@/features/publish/lib/select";
import { NOUN, type Target } from "@/features/publish/lib/target";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  target: Target;
  /** The person has publish.restore. */
  canRestore: boolean;
  /** The product or collection version, sent with Restore. Not used by the site. */
  entityVersion?: number;
  /** Shown under the list, for example that prices and stock are not brought back. */
  restoreNote?: string;
  onRestored: (result: RestoreResult) => void;
};

type RowProps = { item: VersionItem; selected: boolean; onToggle: (n: number) => void };

const Row = memo(function Row({ item, selected, onToggle }: RowProps) {
  return (
    <li>
      <button
        type="button"
        aria-pressed={selected}
        onClick={() => onToggle(item.version)}
        className={cn("flex min-h-14 w-full flex-col gap-1 border-b border-border px-4 py-3 text-left outline-none transition-colors hover:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset sm:px-5", selected && "bg-surface")}
      >
        <span className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
          Version {item.version}
          {item.is_live ? <Badge variant="default">Live</Badge> : null}
          {item.restored_from ? <Badge variant="outline">Restored from v{item.restored_from}</Badge> : null}
          {selected ? <Badge variant="secondary">Selected</Badge> : null}
        </span>
        <span className="text-xs text-muted-foreground">
          {item.published_by_name}, {formatStamp(item.created_at)}
        </span>
        {item.note ? <span className="text-sm break-words text-foreground">{item.note}</span> : null}
      </button>
    </li>
  );
});

function ListSkeleton() {
  return (
    <div aria-busy aria-label="Loading versions" className="grid">
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="grid gap-2 border-b border-border px-4 py-3 sm:px-5">
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
        </div>
      ))}
    </div>
  );
}

function Compare({ target, selected, versions }: { target: Target; selected: number[]; versions: readonly VersionItem[] }) {
  const one = selected.length === 1;
  const live = one && versions.find((v) => v.version === selected[0])?.is_live === true;
  const [a, b] = [...selected].sort((x, y) => x - y);
  const diff = useDiff(target, one ? "live" : a, one ? selected[0] : b, selected.length > 0 && !live);
  if (selected.length === 0) return <p className="px-4 py-4 text-sm text-muted-foreground sm:px-5">Pick a version to see how it differs from the live one. Pick two to compare them.</p>;
  if (live) return <p className="px-4 py-4 text-sm text-muted-foreground sm:px-5">This is the version on the store now.</p>;
  return (
    <section aria-label="Differences" className="px-4 py-3 sm:px-5">
      <h3 className="mb-1 text-sm font-medium text-foreground">{diff.data ? `${diff.data.from_label} to ${diff.data.to_label}` : "Differences"}</h3>
      {diff.isPending ? (
        <div aria-busy aria-label="Loading the differences" className="grid gap-2 py-2">
          {[0, 1, 2].map((i) => <Skeleton key={i} className={cn("h-4", skeletonWidth(i))} />)}
        </div>
      ) : diff.isError ? (
        <p className="py-2 text-sm text-danger" role="alert">{errorMessage(diff.error)}</p>
      ) : (
        <DiffView changes={diff.data.changes} unchangedCount={diff.data.unchanged_count} />
      )}
    </section>
  );
}

/** Every version, newest first. Pick one to compare with the live one, two to compare them, and Restore one into the working copy. */
export function VersionHistorySheet({ open, onOpenChange, target, canRestore, entityVersion, restoreNote, onRestored }: Props) {
  return open ? <Body open onOpenChange={onOpenChange} target={target} canRestore={canRestore} entityVersion={entityVersion} restoreNote={restoreNote} onRestored={onRestored} /> : null;
}

function Body({ onOpenChange, target, canRestore, entityVersion, restoreNote, onRestored }: Props) {
  const [page, setPage] = useState(1);
  const [size, setSize] = useState<(typeof versionSizes)[number]>(10);
  const [selected, setSelected] = useState<number[]>([]);
  const [asking, setAsking] = useState<{ replace: boolean } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const list = useVersions(target, page, size, true);
  const restore = useRestoreVersion(target);
  const items = list.data?.items ?? [];
  const picked = selected.length === 1 ? items.find((v) => v.version === selected[0]) : undefined;
  const canRestoreIt = canRestore && picked !== undefined && !picked.is_live;
  const noun = NOUN[target.kind];

  const run = () => {
    if (!picked || !asking) return;
    setError(null);
    restore.mutate(
      { n: picked.version, body: target.kind === "site" ? (asking.replace ? { replace_draft: true } : {}) : { version: entityVersion } },
      {
        onSuccess: (r) => {
          setAsking(null);
          onOpenChange(false);
          onRestored(r);
        },
        onError: (e) => {
          if (e instanceof ApiError && e.code === "DRAFT_EXISTS") setAsking({ replace: true });
          else setError(errorMessage(e));
        },
      },
    );
  };

  const footer = canRestore ? (
    <>
      <p className="mr-auto min-w-0 flex-1 text-xs text-muted-foreground">{restoreNote ?? "Restore puts the old version in the working copy. Nothing goes live until you publish."}</p>
      <Button type="button" className="h-11 px-4 sm:h-9" disabled={!canRestoreIt} onClick={() => { setError(null); setAsking({ replace: false }); }}>
        <RotateCcw aria-hidden strokeWidth={1.5} />
        {picked ? `Restore version ${picked.version}` : "Restore"}
      </Button>
    </>
  ) : (
    <p className="text-xs text-muted-foreground">Your role can look at versions but not restore them.</p>
  );

  return (
    <>
      <DetailSheet open onOpenChange={onOpenChange} title="Version history" description={`Every time this ${noun} was published`} footer={footer}>
        {list.isPending ? (
          <ListSkeleton />
        ) : list.isError && !list.data ? (
          <EmptyState icon={RotateCcw} title="The versions did not load" text={errorMessage(list.error)} action={<Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void list.refetch()}>Try again</Button>} />
        ) : items.length === 0 ? (
          <EmptyState icon={RotateCcw} title="Nothing published yet" text={`The first time you publish this ${noun}, it appears here.`} />
        ) : (
          <>
            <ul aria-label="Versions">
              {items.map((v) => (
                <Row key={v.version} item={v} selected={selected.includes(v.version)} onToggle={(n) => setSelected((s) => toggleVersion(s, n))} />
              ))}
            </ul>
            <Pagination page={page} size={size} total={list.data?.total ?? 0} sizes={versionSizes} onPageChange={setPage} onSizeChange={(s) => { setSize(s); setPage(1); }} />
            <Compare target={target} selected={selected} versions={items} />
          </>
        )}
      </DetailSheet>
      <ConfirmDialog
        open={asking !== null}
        onOpenChange={(o) => !o && !restore.isPending && setAsking(null)}
        title={asking?.replace ? "Replace the draft?" : `Restore version ${picked?.version ?? ""}?`}
        description={asking?.replace ? "There is already an unpublished draft. Restoring replaces it." : `It goes into the working copy of this ${noun} so you can look it over. Nothing changes on the store until you publish.`}
        confirmLabel={asking?.replace ? "Replace and restore" : "Restore"}
        pendingLabel="Restoring"
        pending={restore.isPending}
        error={error}
        onConfirm={run}
      />
    </>
  );
}
