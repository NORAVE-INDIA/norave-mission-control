"use client";

import Link from "next/link";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type PayoutRow, usePayout } from "../api/payouts";

const KIND: Record<string, string> = { payment: "Payment", refund: "Refund", adjustment: "Adjustment", transfer: "Transfer" };

/** A day as people read it from a server time ("5 Dec 2026"), in IST. */
export function dayOfTime(at: string): string {
  return formatDateIst(new Date(at));
}

function RowLine({ r }: { r: PayoutRow }) {
  const differs = r.store_amount_paise !== null && r.store_amount_paise !== r.amount_paise;
  const unknown = (r.type === "payment" || r.type === "refund") && r.store_amount_paise === null;
  return (
    <li className="grid gap-0.5 border-b border-border py-2 text-sm last:border-b-0">
      <span className="flex items-baseline justify-between gap-3">
        <span>
          {KIND[r.type] ?? r.type}
          {r.order_number ? (
            <>
              {" "}
              on{" "}
              <Link href={`/orders?open=${encodeURIComponent(r.order_id)}`} className="underline underline-offset-4">
                {r.order_number}
              </Link>
            </>
          ) : null}
        </span>
        <span className={cn("tabular-nums", r.type === "payment" ? "text-foreground" : "text-muted-foreground")}>
          {r.type === "payment" ? "" : r.credit_paise > 0 && r.debit_paise === 0 ? "Plus " : "Less "}
          {formatPaise(r.amount_paise)}
        </span>
      </span>
      <span className="text-xs text-muted-foreground">
        {dayOfTime(r.at)}
        {r.method ? `, ${r.method.toUpperCase()}` : ""}
        {r.fee_paise > 0 ? `, Razorpay fee ${formatPaise(r.fee_paise)} with ${formatPaise(r.tax_paise)} GST` : ""}
      </span>
      {unknown ? <span className="text-xs text-danger">Not one of the store&apos;s orders.</span> : null}
      {differs && r.store_amount_paise !== null ? <span className="text-xs text-danger">The order says {formatPaise(r.store_amount_paise)}.</span> : null}
    </li>
  );
}

function RowsSkeleton() {
  return (
    <ul aria-busy aria-label="Loading the payout" className="grid gap-3 p-4 sm:p-5">
      {[0, 1, 2, 3, 4].map((i) => (
        <li key={i} className="grid gap-1.5">
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
        </li>
      ))}
    </ul>
  );
}

/** One payout: what it paid into the bank, its bank reference, and every payment, refund and adjustment in it. */
export function PayoutSheet({ id, onClose }: { id: string; onClose: () => void }) {
  const p = usePayout(id);
  return (
    <DetailSheet
      open
      onOpenChange={(o) => !o && onClose()}
      title={p.data ? `${formatPaise(p.data.amount_paise)} paid out` : "A payout"}
      description={p.data ? `${dayOfTime(p.data.paid_at)}${p.data.utr ? `, bank reference ${p.data.utr}` : ""}` : undefined}
    >
      {p.isPending ? (
        <RowsSkeleton />
      ) : p.error ? (
        <div className="grid gap-3 p-4 sm:p-5">
          <p role="alert" className="text-sm text-danger">
            {errorMessage(p.error)}
          </p>
          <Button type="button" variant="outline" className="h-11 w-fit sm:h-9" onClick={onClose}>
            Back to the payouts
          </Button>
        </div>
      ) : (
        <div className="grid gap-3 p-4 sm:p-5">
          <p className="text-sm text-muted-foreground">
            {p.data.payments} {p.data.payments === 1 ? "payment" : "payments"}, {p.data.refunds} {p.data.refunds === 1 ? "refund" : "refunds"}. Razorpay kept{" "}
            {formatPaise(p.data.fee_paise)} in fees.
          </p>
          {p.data.rows.length === 0 ? (
            <p className="text-sm text-muted-foreground">Razorpay has not sent this payout&apos;s rows yet.</p>
          ) : (
            <ul aria-label="In this payout">
              {p.data.rows.map((r) => (
                <RowLine key={`${r.type}-${r.entity_id}`} r={r} />
              ))}
            </ul>
          )}
        </div>
      )}
    </DetailSheet>
  );
}
