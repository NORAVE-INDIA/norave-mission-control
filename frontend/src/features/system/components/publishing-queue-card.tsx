"use client";

import { NewsPart, RowDot } from "@/features/news/components/news-bits";
import { ChevronDown, RotateCw, Send } from "lucide-react";
import { memo, useId, useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Pagination } from "@/components/shared/pagination";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import { useDeadOutbox, useOutboxSummary, useSettleOutbox, type OutboxItem, type QueueAction } from "../api/outbox";
import { eventMeaning, eventText, reasonText } from "../lib/outbox-text";

const SIZES = [10, 20, 50] as const;

type RowProps = { item: OutboxItem; busy: boolean; canManage: boolean; onSettle: (action: QueueAction, id: string) => void };

/** One change that gave up: what it is and why, with its details a tap away, and Retry or Dismiss. */
const DeadRow = memo(function DeadRow({ item, busy, canManage, onSettle }: RowProps) {
  const [open, setOpen] = useState(false);
  const detailsId = useId();
  const name = `${eventText(item.event)}: ${item.about}`;
  return (
    <li className="border-b border-border py-3 last:border-b-0">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <p className="text-sm font-medium text-foreground">
            {eventText(item.event)}: <span className="break-words">{item.about}</span>
          </p>
          <p className="text-xs text-muted-foreground">
            {formatStamp(item.created_at)}. {reasonText(item.last_status, item.last_error)}.
          </p>
          <button
            type="button"
            aria-expanded={open}
            aria-controls={detailsId}
            onClick={() => setOpen((v) => !v)}
            className="-ml-1 inline-flex min-h-11 w-fit items-center gap-1 px-1 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-9"
          >
            {open ? "Hide details" : "Show details"}
            <ChevronDown aria-hidden className={cn("size-3.5 transition-transform motion-reduce:transition-none", open && "rotate-180")} strokeWidth={1.5} />
            <RowDot tab="/system" row={item.id} />
          </button>
        </div>
        {canManage ? (
          <div className="flex shrink-0 gap-2">
            <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={busy} aria-label={`Retry ${name}`} onClick={() => onSettle("retry", item.id)}>
              Retry
            </Button>
            <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" disabled={busy} aria-label={`Dismiss ${name}`} onClick={() => onSettle("dismiss", item.id)}>
              Dismiss
            </Button>
          </div>
        ) : null}
      </div>
      {/* Its news is seen once the details are open (Blinking Dot); closed, the part and its dot are hidden. */}
      <NewsPart key={open ? "open" : "closed"} row={item.id} part="details" className={open ? "mt-2" : "hidden"}>
      <dl id={detailsId} hidden={!open} className="grid gap-x-6 gap-y-2 pr-6 text-xs sm:grid-cols-2">
        <Detail label="What it does" value={eventMeaning(item.event)} wide />
        <Detail label="Made" value={formatStamp(item.created_at)} />
        <Detail label="Gave up" value={item.gave_up_at ? formatStamp(item.gave_up_at) : "Unknown"} />
        <Detail label="Tries" value={`${item.attempts} ${item.attempts === 1 ? "try" : "tries"}`} />
        <Detail label="Last answer" value={reasonText(item.last_status, item.last_error)} />
        <Detail label="If you retry" value="It is sent once more now, then every 30 minutes until the store takes it." wide />
        <Detail label="If you dismiss" value="It is never sent. It stays in the records, and the audit log says who dismissed it." wide />
      </dl>
      </NewsPart>
    </li>
  );
});

function Detail({ label, value, wide }: { label: string; value: string; wide?: boolean }) {
  return (
    <div className={cn("flex min-w-0 flex-col gap-0.5", wide && "sm:col-span-2")}>
      <dt className="tracking-label text-[0.62rem] uppercase text-muted-foreground">{label}</dt>
      <dd className="text-foreground">{value}</dd>
    </div>
  );
}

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

/** Changes still on their way to the store, and the ones that gave up, with Retry and Dismiss for owners and admins. */
export function PublishingQueueCard({ className }: { className?: string }) {
  const { can } = useSession();
  const canRetry = can("outbox.manage");
  const summary = useOutboxSummary();
  const [wanted, setPage] = useState(1);
  const [size, setSize] = useState<(typeof SIZES)[number]>(10);
  const lastPage = Math.max(1, Math.ceil((summary.data?.dead ?? 0) / size));
  const page = Math.min(wanted, lastPage);
  const dead = useDeadOutbox(page, size, canRetry && (summary.data?.dead ?? 0) > 0);
  const retry = useSettleOutbox();
  const [all, setAll] = useState<QueueAction | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const s = summary.data;

  const run = (action: QueueAction, id: string | null) => {
    setProblem(null);
    retry.mutate({ action, id }, { onSuccess: () => { setAll(null); heading.current?.focus(); }, onError: (e) => { setAll(null); setProblem(errorMessage(e)); } });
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
                  <div className="flex gap-2">
                    <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={retry.isPending} onClick={() => setAll("retry")}>
                      Retry all
                    </Button>
                    <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" disabled={retry.isPending} onClick={() => setAll("dismiss")}>
                      Dismiss all
                    </Button>
                  </div>
                ) : null}
              </div>
              {!canRetry ? <p className="text-xs text-muted-foreground">Only owners and admins can retry or dismiss them.</p> : null}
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
                        <DeadRow key={i.id} item={i} busy={retry.isPending} canManage onSettle={run} />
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
      <ConfirmDialog
        open={all !== null}
        onOpenChange={(o) => !o && !retry.isPending && setAll(null)}
        title={all === "dismiss" ? "Dismiss all?" : "Retry all?"}
        description={all === "dismiss" ? "Every change that gave up is set aside and never sent. They stay in the records." : "Every change that gave up is sent to the store again."}
        confirmLabel={all === "dismiss" ? "Dismiss all" : "Retry all"}
        pendingLabel={all === "dismiss" ? "Dismissing" : "Retrying"}
        pending={retry.isPending}
        onConfirm={() => all && run(all, null)}
      />
    </Panel>
  );
}
