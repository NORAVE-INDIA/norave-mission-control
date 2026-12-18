"use client";

import { Banknote, Landmark, Percent, Receipt, RefreshCw, TrendingUp, Undo2 } from "lucide-react";
import Link from "next/link";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { MonthStepper } from "@/components/shared/month-stepper";
import { PageHeader } from "@/components/shared/page-header";
import { Button, buttonVariants } from "@/components/ui/button";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { MarkAllSeen, RowDot } from "@/features/news/components/news-bits";
import { errorMessage } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { thisMonth } from "@/lib/month";
import { cn } from "@/lib/utils";

import { type LookItem, type PayoutLine, type PayoutsView as View, useCheckPayouts, useMarkReviewed, usePayouts } from "../api/payouts";
import { PayoutSheet, dayOfTime } from "./payout-sheet";

const MONTH = /^\d{4}-(0[1-9]|1[0-2])$/;

const STATUS: Record<string, string> = { processed: "Paid in", failed: "Did not reach the bank", created: "On its way" };

function statusOf(s: string): string {
  return STATUS[s] ?? s;
}

const COLUMNS: Column<PayoutLine>[] = [
  { id: "day", header: "Day", cell: (p) => <span className="text-sm tabular-nums">{dayOfTime(p.paid_at)}</span> },
  { id: "amount", header: "Paid into the bank", cell: (p) => <span className="text-sm tabular-nums">{formatPaise(p.amount_paise)}</span> },
  { id: "in", header: "In it", cell: (p) => <span className="text-sm">{p.payments} paid, {p.refunds} refunded</span> },
  { id: "fees", header: "Razorpay fees", cell: (p) => <span className="text-sm tabular-nums">{formatPaise(p.fee_paise)}</span> },
  { id: "utr", header: "Bank reference", cell: (p) => <span className="font-mono text-xs">{p.utr || "Not yet"}</span> },
  { id: "status", header: "Now", cell: (p) => <span className={cn("text-sm", p.status === "failed" && "text-danger")}>{statusOf(p.status)}</span> },
];

function PayoutCard({ p, onOpen }: { p: PayoutLine; onOpen: () => void }) {
  return (
    <button type="button" onClick={onOpen} className="grid w-full gap-1 text-left">
      <span className="flex items-baseline justify-between gap-3">
        <span className="text-sm text-foreground">{dayOfTime(p.paid_at)}</span>
        <span className="text-sm tabular-nums">{formatPaise(p.amount_paise)}</span>
      </span>
      <span className="text-xs text-muted-foreground">
        {p.payments} paid, {p.refunds} refunded, fees {formatPaise(p.fee_paise)}. <span className={cn(p.status === "failed" && "text-danger")}>{statusOf(p.status)}</span>
      </span>
    </button>
  );
}

/** What the saved keys mean for this page, and when Razorpay was last read. */
function SyncLine({ sync, canKeys }: { sync: View["sync"]; canKeys: boolean }) {
  if (sync.keys === "none" || sync.keys === "test") {
    return (
      <p className="mb-4 text-sm text-muted-foreground">
        {sync.keys === "none" ? "Razorpay's keys are not saved yet." : "Razorpay's test keys are saved."} Payouts come only with the live keys, so this page fills once they are
        saved.{" "}
        {canKeys ? (
          <Link href="/integrations" className="text-foreground underline underline-offset-4">
            Open Integrations
          </Link>
        ) : (
          "The owner saves them in Integrations."
        )}
      </p>
    );
  }
  return (
    <p className="mb-4 text-sm text-muted-foreground">
      {sync.last_ok_at ? `Last checked ${formatDateTime(new Date(sync.last_ok_at))}. Checked every half hour.` : "Not checked yet. Check now reads Razorpay at once."}
    </p>
  );
}

function LookRow({ it, onReviewed, reviewing }: { it: LookItem; onReviewed: (it: LookItem) => void; reviewing: boolean }) {
  return (
    <li className="flex flex-wrap items-start justify-between gap-3 border-b border-border py-3 text-sm last:border-b-0">
      <span className="flex min-w-0 items-start gap-2">
        <RowDot tab="/payouts" row={it.key} />
        <span className="grid gap-0.5">
          <span>{it.line}</span>
          {it.order_id ? (
            <Link href={`/orders?open=${encodeURIComponent(it.order_id)}`} className="w-fit text-xs underline underline-offset-4">
              Open {it.order_number}
            </Link>
          ) : null}
        </span>
      </span>
      {it.type ? (
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={reviewing} onClick={() => onReviewed(it)}>
          Mark reviewed
        </Button>
      ) : null}
    </li>
  );
}

/** The page while it loads, in the shape it will have. */
export function PayoutsSkeleton() {
  return (
    <div aria-busy aria-label="Loading the payouts">
      <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <KpiTileSkeleton key={i} />
        ))}
      </div>
      <div className="border border-border">
        <EntityTableSkeleton columns={COLUMNS.length} />
      </div>
    </div>
  );
}

/**
 * Razorpay payouts (Phase 10): Razorpay's record of the money it paid into the bank, matched to the store's orders
 * and refunds. Needs a look at the top (a loud Blinking Dot each); the month's money in tiles; the payouts, each
 * opening to its payments and refunds. Owners, admins and finance only. The month and the open payout live in the
 * address.
 */
export function PayoutsView() {
  const { can } = useSession();
  const canKeys = can("integrations.manage");
  const canMargin = can("costs.view");
  const { params, go } = useListParams();
  const asked = params.get("month") ?? "";
  const month = MONTH.test(asked) && asked <= thisMonth() ? asked : thisMonth();
  const open = params.get("payout");
  const data = usePayouts(month);
  const check = useCheckPayouts();
  const review = useMarkReviewed();
  const live = data.data?.sync.keys === "live";
  return (
    <>
      <PageHeader
        title="Razorpay payouts"
        description="The money Razorpay pays into the bank, less its fees and any refunds, matched to the store's orders. Anything that does not match is at the top."
        action={
          <div className="flex flex-wrap items-center gap-2">
            <MarkAllSeen tab="/payouts" />
            {canMargin ? (
              // Razorpay's fees count in each order's margin (13b).
              <Link href="/margin" className={cn(buttonVariants({ variant: "outline" }), "h-11 gap-2 px-3 sm:h-9")}>
                <TrendingUp aria-hidden className="size-4" strokeWidth={1.5} />
                See margins
              </Link>
            ) : null}
            <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-9" disabled={check.isPending || !live} onClick={() => check.mutate()}>
              <RefreshCw aria-hidden strokeWidth={1.5} className="size-4" />
              {check.isPending ? "Checking" : "Check now"}
            </Button>
          </div>
        }
      />
      {data.data ? <SyncLine sync={data.data.sync} canKeys={canKeys} /> : null}
      {check.data?.problem ? (
        <p role="alert" className="mb-4 text-sm text-danger">
          {check.data.problem}
        </p>
      ) : null}
      {check.error ? (
        <p role="alert" className="mb-4 text-sm text-danger">
          {errorMessage(check.error)}
        </p>
      ) : null}
      {review.error ? (
        <p role="alert" className="mb-4 text-sm text-danger">
          {errorMessage(review.error)}
        </p>
      ) : null}
      {data.isPending ? (
        <PayoutsSkeleton />
      ) : data.error ? (
        <div className="border border-border">
          <LoadFailed icon={Banknote} title="The payouts did not load" error={data.error} onRetry={() => void data.refetch()} />
        </div>
      ) : (
        <div className={cn("grid gap-6 transition-opacity duration-150", data.isPlaceholderData && "opacity-60")}>
          {data.data.needs_look.length > 0 ? (
            <section aria-labelledby="pay-look" className="grid gap-2 border border-danger/40 p-4">
              <h2 id="pay-look" className="font-display text-lg">
                Needs a look
              </h2>
              <ul aria-label="Needs a look">
                {data.data.needs_look.map((it) => (
                  <LookRow key={it.key} it={it} reviewing={review.isPending} onReviewed={(row) => review.mutate({ type: row.type, entityId: row.entity_id })} />
                ))}
              </ul>
            </section>
          ) : null}
          <div>
            <MonthStepper month={month} onChange={(m) => go({ month: m })} />
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
              <KpiTile label="Paid into the bank" icon={Landmark} value={formatPaise(data.data.month.paid_in_paise)} />
              <KpiTile label="Razorpay fees" icon={Receipt} value={formatPaise(data.data.month.fee_paise)} hint="With the GST on them" />
              <KpiTile label="GST on the fees" icon={Percent} value={formatPaise(data.data.month.tax_paise)} hint="May be claimed back" href={`/expenses?view=credit&month=${month}`} />
              <KpiTile label="Refunds taken back" icon={Undo2} value={formatPaise(data.data.month.refunds_paise)} />
            </div>
          </div>
          {data.data.payouts.length === 0 ? (
            <div className="border border-border">
              <EmptyState icon={Landmark} title="No payouts this month" text={live ? "Razorpay pays out a few working days after a payment." : "Payouts appear once Razorpay's live keys are saved."} />
            </div>
          ) : (
            <EntityTable label="Payouts" columns={COLUMNS} rows={data.data.payouts} rowKey={(p) => p.id} onRowClick={(p) => go({ payout: p.id })} renderCard={(p) => <PayoutCard p={p} onOpen={() => go({ payout: p.id })} />} />
          )}
        </div>
      )}
      {open ? <PayoutSheet key={open} id={open} onClose={() => go({ payout: "" })} /> : null}
    </>
  );
}
