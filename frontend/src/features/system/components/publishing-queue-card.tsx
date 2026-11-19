"use client";

import { RotateCw, Send } from "lucide-react";
import { memo, useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Pagination } from "@/components/shared/pagination";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import { useDeadOutbox, useOutboxSummary, useRetryOutbox, type OutboxItem } from "../api/outbox";
import { eventText, reasonText } from "../lib/outbox-text";

const SIZES = [10, 20, 50] as const;

type RowProps = { item: OutboxItem; busy: boolean; canRetry: boolean; onRetry: (id: string) => void };

const DeadRow = memo(function DeadRow({ item, busy, canRetry, onRetry }: RowProps) {
  return (
    <li className="flex flex-col gap-2 border-b border-border py-3 last:border-b-0 sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0">
        <p className="text-sm font-medium text-foreground">
          {eventText(item.event)}: <span className="break-words">{item.about}</span>
        </p>
        <p className="text-xs text-muted-foreground">
          {formatStamp(item.created_at)}. {reasonText(item.last_status, item.last_error)}. {item.attempts} {item.attempts === 1 ? "try" : "tries"}.
        </p>
      </div>
      {canRetry ? (
        <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" disabled={busy} aria-label={`Retry ${eventText(item.event)}: ${item.about}`} onClick={() => onRetry(item.id)}>
          Retry
        </Button>
      ) : null}
    </li>
  );
});

function Stat({ label, value, warn }: { label: string; value: string; warn?: boolean }) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <dt className="tracking-label text-[0.62rem] uppercase text-muted-foreground">{label}</dt>
      <dd className={cn("text-sm tabular-nums", warn ? "font-medium text-danger" : "text-foreground")}>{value}</dd>
    </div>
  );
}

function QueueSkeleton() {
  return (
    <div aria-busy aria-label="Loading the publishing queue" className="grid gap-4">
      <div className="grid grid-cols-2 gap-4 sm:grid-cols-3">
        {[0, 1, 2].map((i) => (
          <div key={i} className="flex flex-col gap-2">
            <Skeleton className="h-2.5 w-16" />
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
          </div>
        ))}
      </div>
      {[3, 4].map((i) => (
        <Skeleton key={i} className={cn("h-4", skeletonWidth(i))} />
      ))}
    </div>
  );
}

/** Changes still on their way to the store, and the ones that gave up, with Retry for owners and admins. */
export function PublishingQueueCard({ className }: { className?: string }) {
  const { can } = useSession();
  const canRetry = can("outbox.manage");
  const summary = useOutboxSummary();
  const [wanted, setPage] = useState(1);
  const [size, setSize] = useState<(typeof SIZES)[number]>(10);
  const lastPage = Math.max(1, Math.ceil((summary.data?.dead ?? 0) / size));
  const page = Math.min(wanted, lastPage);
  const dead = useDeadOutbox(page, size, canRetry && (summary.data?.dead ?? 0) > 0);
  const retry = useRetryOutbox();
  const [all, setAll] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const s = summary.data;

  const run = (id: string | null) => {
    setProblem(null);
    retry.mutate(id, { onSuccess: () => { setAll(false); heading.current?.focus(); }, onError: (e) => { setAll(false); setProblem(errorMessage(e)); } });
  };

  return (
    <Panel
      title="Publishing queue"
      icon={Send}
      description="Changes on their way to the store"
      className={className}
      action={
        <Button variant="ghost" size="icon" aria-label="Check again" title="Check again" disabled={summary.isFetching} onClick={() => void summary.refetch()} className="size-11 sm:size-9">
          <RotateCw className={cn("size-4", summary.isFetching && "animate-spin motion-reduce:animate-none")} strokeWidth={1.5} />
        </Button>
      }
    >
      {summary.isPending ? (
        <QueueSkeleton />
      ) : summary.isError ? (
        <div className="flex flex-col gap-3">
          <p className="text-sm text-foreground">Could not check the queue.</p>
          <p className="text-xs text-muted-foreground">{errorMessage(summary.error)}</p>
          <Button variant="outline" className="h-11 self-start px-4" onClick={() => void summary.refetch()}>
            Try again
          </Button>
        </div>
      ) : s ? (
        <div className="grid gap-4">
          <dl className="grid grid-cols-2 gap-4 sm:grid-cols-3">
            <Stat label="Waiting" value={String(s.pending)} />
            <Stat label="Gave up" value={String(s.dead)} warn={s.dead > 0} />
            <Stat label="Oldest waiting" value={s.oldest_pending_at ? formatStamp(s.oldest_pending_at) : "None"} />
          </dl>
          {s.needs_attention ? <p role="status" className="text-sm font-medium text-danger">Needs attention</p> : null}
          {s.pending === 0 && s.dead === 0 ? <p className="text-sm text-muted-foreground">Nothing waiting. All changes have reached the store.</p> : null}
          {s.pending > 0 ? <p className="text-sm text-muted-foreground">{s.pending === 1 ? "1 change is" : `${s.pending} changes are`} waiting. The store is tried again every 30 minutes.</p> : null}
          {s.dead > 0 ? (
            <section aria-label="Changes that gave up" className="grid gap-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 ref={heading} tabIndex={-1} className="text-sm font-medium text-danger outline-none">{s.dead === 1 ? "1 change needs attention" : `${s.dead} changes need attention`}</h3>
                {canRetry ? (
                  <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={retry.isPending} onClick={() => setAll(true)}>
                    Retry all
                  </Button>
                ) : null}
              </div>
              {!canRetry ? <p className="text-xs text-muted-foreground">Only owners and admins can retry them.</p> : null}
              {problem ? <p role="alert" className="text-sm text-danger">{problem}</p> : null}
              {canRetry ? (
                dead.isPending ? (
                  <QueueSkeleton />
                ) : dead.isError && !dead.data ? (
                  <Button variant="outline" className="h-11 self-start px-4" onClick={() => void dead.refetch()}>Try loading the list again</Button>
                ) : dead.data ? (
                  <>
                    <ul aria-label="Changes that gave up">
                      {dead.data.items.map((i) => (
                        <DeadRow key={i.id} item={i} busy={retry.isPending} canRetry onRetry={run} />
                      ))}
                    </ul>
                    <Pagination page={page} size={size} total={dead.data.total} sizes={SIZES} onPageChange={setPage} onSizeChange={(n) => { setSize(n); setPage(1); }} />
                  </>
                ) : null
              ) : null}
            </section>
          ) : null}
        </div>
      ) : null}
      <ConfirmDialog open={all} onOpenChange={(o) => !o && !retry.isPending && setAll(false)} title="Retry all?" description="Every change that gave up is sent to the store again." confirmLabel="Retry all" pendingLabel="Retrying" pending={retry.isPending} onConfirm={() => run(null)} />
    </Panel>
  );
}
