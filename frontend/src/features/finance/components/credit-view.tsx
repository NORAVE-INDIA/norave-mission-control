"use client";

import { Ban, CircleCheck, Landmark, RefreshCw, Undo2 } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { dayLabel } from "@/components/shared/date-field";
import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { MonthStepper } from "@/components/shared/month-stepper";
import { PxSelect } from "@/components/shared/px-select";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { monthLabel } from "@/lib/month";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type CreditLine, type CreditMonth, useCreditMonth, useSetCredit } from "../api/credit";
import type { Credit } from "../api/expenses";
import { creditWords, seenMonths } from "../lib/credit";

function State({ c }: { c: Credit }) {
  const w = creditWords(c);
  return (
    <span className="grid justify-items-start gap-1">
      <Badge variant={c.state === "seen" ? "default" : c.state === "blocked" || c.state === "no_gstin" ? "outline" : "secondary"}>{w.label}</Badge>
      <span className="text-xs text-muted-foreground">{w.hint}</span>
    </span>
  );
}

type ActionsProps = { line: CreditLine; busy: boolean; onSeen: (l: CreditLine) => void; onBlock: (l: CreditLine) => void; onUndo: (l: CreditLine) => void };

/** What may be done with a bill's credit: seen and block while it waits, undo a mark; nothing where the bill decides. */
function Actions({ line, busy, onSeen, onBlock, onUndo }: ActionsProps) {
  const c = line.credit;
  const waits = c.state === "waiting" || c.state === "waiting_bill";
  const months = waits ? seenMonths(line.day) : [];
  if (c.by_hand) {
    return (
      <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" aria-label={`Undo the mark on ${line.vendor_name}`} disabled={busy} onClick={() => onUndo(line)}>
        <Undo2 aria-hidden strokeWidth={1.5} />
        Undo
      </Button>
    );
  }
  if (!waits) return null;
  return (
    <span className="grid gap-1">
      <span className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" aria-label={`${line.vendor_name} seen in GSTR-2B`} disabled={busy || months.length === 0} onClick={() => onSeen(line)}>
          <CircleCheck aria-hidden strokeWidth={1.5} />
          Seen in 2B
        </Button>
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" aria-label={`Block the credit on ${line.vendor_name}`} disabled={busy} onClick={() => onBlock(line)}>
          <Ban aria-hidden strokeWidth={1.5} />
          Block
        </Button>
      </span>
      {months.length === 0 ? <span className="text-xs text-muted-foreground">Its GSTR-2B is not out yet. A month&apos;s comes out on the 14th of the next.</span> : null}
    </span>
  );
}

function Who({ l }: { l: CreditLine }) {
  return (
    <span className="grid">
      <span className="text-sm text-foreground">{l.vendor_name}</span>
      <span className="text-xs text-muted-foreground">{[l.bill_number ? `Bill ${l.bill_number}` : "", l.category_name].filter(Boolean).join(", ")}</span>
    </span>
  );
}

function Tiles({ m }: { m: CreditMonth }) {
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-3">
      <KpiTile label="Claimable" value={formatPaise(m.claimable_paise)} hint="Seen in GSTR-2B" />
      <KpiTile label="Waiting" value={formatPaise(m.waiting_paise)} hint={m.razorpay_paise > 0 ? "Not claimable yet, Razorpay's fees too" : "Not claimable yet"} />
      <KpiTile label="Blocked" value={formatPaise(m.blocked_paise)} hint="Not claimed" className="col-span-2 lg:col-span-1" />
    </div>
  );
}

/** The month while it loads: three tiles and the table, as laid out. */
export function CreditSkeleton() {
  return (
    <div aria-hidden className="grid gap-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-3">
        <KpiTileSkeleton />
        <KpiTileSkeleton />
        <div className="col-span-2 lg:col-span-1">
          <KpiTileSkeleton />
        </div>
      </div>
      <EntityTableSkeleton columns={5} rows={4} />
    </div>
  );
}

type Props = { month: string; onMonth: (m: string) => void; onOpen: (id: string) => void };

/**
 * Expenses, Input credit (11d): the month's bills with GST by the date on the bill, where each one's credit stands, and
 * what may be claimed, what waits and what is blocked. Owners, admins and finance mark a bill seen in GSTR-2B or blocked.
 * The CA decides what is claimed; nothing here changes the GST returns.
 */
export function CreditView({ month, onMonth, onOpen }: Props) {
  const credit = useCreditMonth(month);
  const set = useSetCredit();
  // Ids only: a dialog reads the line as it is now.
  const [seeingId, setSeeingId] = useState<string | null>(null);
  const [blockingId, setBlockingId] = useState<string | null>(null);
  const [pick, setPick] = useState("");
  const [notice, showNotice] = useTransientMessage(6000);
  const find = (id: string | null) => credit.data?.lines.find((l) => l.id === id) ?? null;
  const seeing = find(seeingId);
  const blocking = find(blockingId);

  const close = () => {
    setSeeingId(null);
    setBlockingId(null);
  };
  // Cancelled: a refusal from the dialog is not left on the page behind it.
  const dismiss = () => {
    set.reset();
    close();
  };
  const mark = (l: CreditLine, state: "seen" | "blocked" | "", m = "") =>
    set.mutate(
      { id: l.id, state, month: m },
      {
        onSuccess: (x) => {
          close();
          showNotice(
            state === "seen"
              ? `${l.vendor_name} is seen in GSTR-2B for ${monthLabel(m)}.`
              : state === "blocked"
                ? `${l.vendor_name} is blocked.`
                : `${l.vendor_name} is back to ${creditWords(x.credit).label.toLowerCase()}.`,
          );
        },
      },
    );
  const onSeen = (l: CreditLine) => {
    set.reset();
    // The bill's own month first: most bills are in the GSTR-2B of the month they are dated.
    setPick(seenMonths(l.day).at(-1) ?? "");
    setSeeingId(l.id);
  };
  const onBlock = (l: CreditLine) => {
    set.reset();
    setBlockingId(l.id);
  };
  const onUndo = (l: CreditLine) => {
    set.reset();
    mark(l, "");
  };

  const columns: Column<CreditLine>[] = [
    { id: "day", header: "Bill date", cell: (l) => <span className="text-sm tabular-nums">{dayLabel(l.day)}</span> },
    { id: "who", header: "Who was paid", cell: (l) => <Who l={l} /> },
    { id: "gst", header: "GST", className: "text-right", cell: (l) => <span className="text-sm tabular-nums">{formatPaise(l.gst_paise)}</span> },
    { id: "state", header: "Credit", cell: (l) => <State c={l.credit} /> },
    { id: "actions", header: "Mark", cell: (l) => <Actions line={l} busy={set.isPending} onSeen={onSeen} onBlock={onBlock} onUndo={onUndo} /> },
  ];
  const card = (l: CreditLine) => (
    <div className="grid gap-2">
      <button type="button" onClick={() => onOpen(l.id)} className="flex items-start justify-between gap-3 text-left">
        <Who l={l} />
        <span className="text-sm tabular-nums">{formatPaise(l.gst_paise)}</span>
      </button>
      <span className="text-xs text-muted-foreground">Bill date {dayLabel(l.day)}</span>
      <State c={l.credit} />
      <Actions line={l} busy={set.isPending} onSeen={onSeen} onBlock={onBlock} onUndo={onUndo} />
    </div>
  );

  return (
    <div className="grid gap-4">
      <MonthStepper month={month} onChange={onMonth} />
      <p role="status" aria-live="polite" className={notice ? "border border-border bg-surface px-4 py-2 text-sm" : "sr-only"}>
        {notice}
      </p>
      {set.error && !seeing && !blocking ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(set.error)}
        </p>
      ) : null}
      {credit.isPending ? (
        <CreditSkeleton />
      ) : credit.error ? (
        <div className="grid gap-3">
          <p role="alert" className="text-sm text-danger">
            {errorMessage(credit.error)}
          </p>
          <Button type="button" variant="outline" className="h-11 w-fit sm:h-9" onClick={() => void credit.refetch()}>
            <RefreshCw aria-hidden strokeWidth={1.5} />
            Try again
          </Button>
        </div>
      ) : (
        <div className={cn("grid gap-4 transition-opacity duration-150", credit.isPlaceholderData && "opacity-60")}>
          <Tiles m={credit.data} />
          <p className="max-w-prose text-sm text-muted-foreground">
            Bills with GST by the date on the bill. Only bills seen in GSTR-2B count as claimable, and the CA decides what is claimed.
          </p>
          {credit.data.razorpay_paise > 0 ? (
            <div className="flex flex-wrap items-center justify-between gap-3 border border-border px-4 py-3">
              <span className="grid gap-0.5">
                <span className="text-sm">Razorpay&apos;s fees, {formatPaise(credit.data.razorpay_paise)} GST</span>
                <span className="text-xs text-muted-foreground">Waiting for Razorpay&apos;s monthly invoice in GSTR-2B.</span>
              </span>
              <Link href={`/payouts?month=${month}`} className="text-sm text-foreground underline underline-offset-4">
                Open Razorpay payouts
              </Link>
            </div>
          ) : null}
          {credit.data.lines.length === 0 ? (
            <div className="border border-border">
              <EmptyState icon={Landmark} title={`No bills with GST in ${monthLabel(month)}`} text="Expenses whose bill shows GST appear here by the date on the bill." />
            </div>
          ) : (
            <EntityTable label="Bills with GST" columns={columns} rows={credit.data.lines} rowKey={(l) => l.id} onRowClick={(l) => onOpen(l.id)} renderCard={card} />
          )}
        </div>
      )}
      <ConfirmDialog
        open={seeing !== null}
        onOpenChange={(o) => !o && !set.isPending && dismiss()}
        title={`Seen in GSTR-2B: ${seeing?.vendor_name ?? "this bill"}`}
        description="Choose the GSTR-2B month that lists this bill. Its GST then counts as claimable."
        confirmLabel="Mark seen"
        pendingLabel="Marking"
        pending={set.isPending}
        submitDisabled={pick === ""}
        error={set.error && seeing ? errorMessage(set.error) : null}
        onConfirm={() => seeing && mark(seeing, "seen", pick)}
      >
        <PxSelect
          label="GSTR-2B month"
          value={pick}
          onChange={setPick}
          items={seeing ? seenMonths(seeing.day).map((m) => ({ value: m, label: monthLabel(m) })) : []}
          className="h-11 sm:h-9"
        />
      </ConfirmDialog>
      <ConfirmDialog
        open={blocking !== null}
        onOpenChange={(o) => !o && !set.isPending && dismiss()}
        title={`Block the credit on ${blocking?.vendor_name ?? "this bill"}?`}
        description="Its GST is then not counted as claimable. GST on gifts, free samples, food and cab rides usually cannot be claimed back."
        confirmLabel="Block it"
        pendingLabel="Blocking"
        pending={set.isPending}
        error={set.error && blocking ? errorMessage(set.error) : null}
        onConfirm={() => blocking && mark(blocking, "blocked")}
      />
    </div>
  );
}
