"use client";

import { CalendarSync, CircleStop, Pause, Pencil, Play, Plus, RefreshCw } from "lucide-react";
import { memo, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { dayLabel } from "@/components/shared/date-field";
import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { NewsPart, RowDot } from "@/features/news/components/news-bits";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { monthLabel } from "@/lib/month";
import { formatPaise } from "@/lib/money";

import type { ExpenseList } from "../api/expenses";
import { type Recurring, useRecurring, useRecurringState } from "../api/recurring";
import { RecurringSheet } from "./recurring-sheet";

const STATE: Record<Recurring["state"], string> = { active: "Active", paused: "Paused", ended: "Ended" };

/** "On the 5th of each month", with the last day for 29 to 31. */
function dayText(dom: number): string {
  const n = dom % 10 === 1 && dom !== 11 ? "st" : dom % 10 === 2 && dom !== 12 ? "nd" : dom % 10 === 3 && dom !== 13 ? "rd" : "th";
  return dom >= 29 ? `On the ${dom}${n}, or the month's last day` : `On the ${dom}${n} of each month`;
}

function nextText(r: Recurring): string {
  if (r.state === "ended") return r.ends_on ? `Ended ${dayLabel(r.ends_on)}` : "Ended";
  if (r.state === "paused") return "Paused";
  return `Next ${dayLabel(r.next_due)}`;
}

type RowActionsProps = { r: Recurring; busy: boolean; onEdit: (r: Recurring) => void; onState: (r: Recurring, action: "pause" | "resume") => void; onEnd: (r: Recurring) => void };

const RowActions = memo(function RowActions({ r, busy, onEdit, onState, onEnd }: RowActionsProps) {
  if (!r.can_change) return <span className="text-xs text-muted-foreground">{r.state === "ended" ? "" : "The partner who pays it, or finance, changes it."}</span>;
  return (
    <div className="flex flex-wrap gap-2" onClick={(e) => e.stopPropagation()}>
      <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={busy} onClick={() => onEdit(r)}>
        <Pencil aria-hidden strokeWidth={1.5} />
        Change
      </Button>
      {r.state === "paused" ? (
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={busy} onClick={() => onState(r, "resume")}>
          <Play aria-hidden strokeWidth={1.5} />
          Resume
        </Button>
      ) : (
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={busy} onClick={() => onState(r, "pause")}>
          <Pause aria-hidden strokeWidth={1.5} />
          Pause
        </Button>
      )}
      <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={busy} onClick={() => onEnd(r)}>
        <CircleStop aria-hidden strokeWidth={1.5} />
        End
      </Button>
    </div>
  );
});

function Who({ r }: { r: Recurring }) {
  return (
    <span className="grid gap-0.5">
      <span className="inline-flex items-center gap-2 text-sm text-foreground">
        {r.vendor_name}
        <RowDot tab="/expenses" row={`recurring-${r.id}`} />
      </span>
      <span className="text-xs text-muted-foreground">{[r.category_name, r.description].filter(Boolean).join(", ")}</span>
      {r.pause_reason ? (
        <NewsPart row={`recurring-${r.id}`} part="" className="text-xs text-danger">
          {r.pause_reason}
        </NewsPart>
      ) : null}
    </span>
  );
}

type Props = { list: ExpenseList; mayAdd: boolean; money: boolean };

/**
 * Expenses, Recurring (11c): every cost that comes each month, what it is, its day and when it is next added. Owners,
 * admins and finance look after every one; a partner adds, changes, pauses and ends the ones they pay.
 */
export function RecurringView({ list, mayAdd, money }: Props) {
  const costs = useRecurring();
  const state = useRecurringState();
  const [editing, setEditing] = useState<Recurring | "new" | null>(null);
  // The id only: confirming reads the row as it is now, so a retry after someone else's change sends its new version.
  const [endingId, setEndingId] = useState<string | null>(null);
  const ending = costs.data?.items.find((r) => r.id === endingId) ?? null;
  const [notice, showNotice] = useTransientMessage(6000);
  const noPartners = list.partners.length === 0;

  const run = (r: Recurring, action: "pause" | "resume" | "end", done: string) =>
    state.mutate({ id: r.id, action, version: r.version }, { onSuccess: () => { showNotice(done); setEndingId(null); } });
  const onEnd = (r: Recurring) => {
    state.reset(); // an earlier action's problem is not this one's
    setEndingId(r.id);
  };
  const onState = (r: Recurring, action: "pause" | "resume") => {
    state.reset();
    run(r, action, action === "pause" ? `${r.vendor_name} is paused. Nothing is added until you resume it.` : `${r.vendor_name} is on again from its next day.`);
  };

  const columns: Column<Recurring>[] = [
    { id: "who", header: "Who is paid", cell: (r) => <Who r={r} /> },
    { id: "amount", header: "Each month", cell: (r) => <span className="text-sm tabular-nums">{formatPaise(r.total_paise)}</span> },
    { id: "day", header: "When", cell: (r) => <span className="grid text-sm"><span>{dayText(r.day_of_month)}</span><span className="text-xs text-muted-foreground tabular-nums">{nextText(r)}</span></span> },
    { id: "paid", header: "Paid by", cell: (r) => <span className="text-sm text-muted-foreground">{r.paid_by === "partner" ? r.paid_by_name : "The company"}</span> },
    { id: "state", header: "State", cell: (r) => <Badge variant={r.state === "active" ? "default" : "outline"}>{STATE[r.state]}</Badge> },
    { id: "actions", header: "Actions", cell: (r) => <RowActions r={r} busy={state.isPending} onEdit={setEditing} onState={onState} onEnd={onEnd} /> },
  ];
  const card = (r: Recurring) => (
    <div className="grid gap-2">
      <div className="flex items-start justify-between gap-3">
        <Who r={r} />
        <span className="text-sm tabular-nums">{formatPaise(r.total_paise)}</span>
      </div>
      <p className="text-xs text-muted-foreground">
        {dayText(r.day_of_month)}. {nextText(r)}. {r.paid_by === "partner" ? `Paid by ${r.paid_by_name}` : "Paid by the company"}.
        {r.last_month ? ` Last added for ${monthLabel(r.last_month)}.` : ""}
      </p>
      <RowActions r={r} busy={state.isPending} onEdit={setEditing} onState={onState} onEnd={onEnd} />
    </div>
  );

  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="max-w-prose text-sm text-muted-foreground">Costs that come every month go into Expenses by themselves on their day, once, split between the partners by their shares that day.</p>
        {mayAdd ? (
          <Button type="button" className="h-11 gap-2 sm:h-9" disabled={noPartners} onClick={() => setEditing("new")}>
            <Plus aria-hidden strokeWidth={1.5} />
            New recurring cost
          </Button>
        ) : null}
      </div>
      <p role="status" aria-live="polite" className={notice ? "border border-border bg-surface px-4 py-2 text-sm" : "sr-only"}>
        {notice}
      </p>
      {state.error ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(state.error)}
        </p>
      ) : null}
      {costs.isPending ? (
        <EntityTableSkeleton columns={6} rows={3} />
      ) : costs.error ? (
        <div className="grid gap-3">
          <p role="alert" className="text-sm text-danger">
            {errorMessage(costs.error)}
          </p>
          <Button type="button" variant="outline" className="h-11 w-fit sm:h-9" onClick={() => void costs.refetch()}>
            <RefreshCw aria-hidden strokeWidth={1.5} />
            Try again
          </Button>
        </div>
      ) : costs.data.items.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={CalendarSync} title="No recurring costs yet" text={mayAdd ? "Add the domain, a tool or a subscription with New recurring cost." : "Recurring costs appear here once finance or a partner adds one."} />
        </div>
      ) : (
        <EntityTable label="Recurring costs" columns={columns} rows={costs.data.items} rowKey={(r) => r.id} renderCard={card} />
      )}
      {editing ? <RecurringSheet cost={editing === "new" ? null : editing} list={list} money={money} onClose={() => setEditing(null)} onSaved={showNotice} /> : null}
      <ConfirmDialog
        open={ending !== null}
        onOpenChange={(o) => !o && !state.isPending && setEndingId(null)}
        title={`End ${ending?.vendor_name ?? "this recurring cost"}?`}
        description="No more months are added. The ones already in Expenses stay, and it stays in this list as ended."
        confirmLabel="End it"
        pendingLabel="Ending"
        pending={state.isPending}
        destructive
        error={state.error && ending ? errorMessage(state.error) : null}
        onConfirm={() => ending && run(ending, "end", `${ending.vendor_name} has ended.`)}
      />
    </div>
  );
}
