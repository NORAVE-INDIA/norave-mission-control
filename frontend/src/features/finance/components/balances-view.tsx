"use client";

import { ArrowRight, Plus, Scale } from "lucide-react";
import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { dayLabel } from "@/components/shared/date-field";
import { EmptyState } from "@/components/shared/empty-state";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type Balance, type Settlement, type SuggestedPayment, useBalances, useDeleteSettlement } from "../api/expenses";
import { payModeLabel } from "../lib/expense";
import { type SettleStart, SettleDialog } from "./settle-dialog";

/** Where a partner stands, in words: owed, owes, or square. */
function standing(net: number, me: boolean): string {
  if (net > 0) return me ? `You are owed ${formatPaise(net)}` : `Is owed ${formatPaise(net)}`;
  if (net < 0) return me ? `You owe ${formatPaise(-net)}` : `Owes ${formatPaise(-net)}`;
  return me ? "You are all square" : "All square";
}

function BalanceCard({ b }: { b: Balance }) {
  return (
    <li className={cn("grid gap-2 border border-border p-4", b.me && "border-foreground")}>
      <span className="flex items-baseline justify-between gap-2">
        <span className="min-w-0 truncate text-sm text-foreground">
          {b.name}
          {b.me ? <span className="text-muted-foreground"> (you)</span> : null}
          {!b.active ? <span className="text-muted-foreground"> (no longer a partner)</span> : null}
        </span>
      </span>
      <span className="font-display text-xl tabular-nums">{standing(b.net_paise, b.me)}</span>
      <span className="grid gap-0.5 text-xs text-muted-foreground tabular-nums">
        <span>Paid for expenses {formatPaise(b.paid_paise)}</span>
        <span>
          {b.me ? "Your" : "Their"} share of those {formatPaise(b.share_paise)}
        </span>
        {b.sent_paise > 0 || b.received_paise > 0 ? (
          <span>
            Payments sent {formatPaise(b.sent_paise)}, received {formatPaise(b.received_paise)}
          </span>
        ) : null}
      </span>
    </li>
  );
}

/** The page while it loads, in the shape it will have. */
export function BalancesSkeleton() {
  return (
    <div aria-busy aria-label="Loading the balances" className="grid gap-6">
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {[0, 1, 2].map((i) => (
          <li key={i} className="grid gap-2 border border-border p-4">
            <Skeleton className={cn("h-3", skeletonWidth(i))} />
            <Skeleton className="h-6 w-[65%]" />
            <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
          </li>
        ))}
      </ul>
      <Skeleton className="h-24 w-full" />
    </div>
  );
}

function PaymentRow({ p, canRecord, onRecord }: { p: SuggestedPayment; canRecord: boolean; onRecord: () => void }) {
  return (
    <li className="flex min-h-11 flex-wrap items-center justify-between gap-3 border-b border-border py-2 text-sm last:border-b-0">
      <span className="inline-flex flex-wrap items-center gap-2">
        {p.from_name}
        <ArrowRight aria-label="pays" strokeWidth={1.5} className="size-4 text-muted-foreground" />
        {p.to_name}
        <span className="tabular-nums text-foreground">{formatPaise(p.amount_paise)}</span>
      </span>
      {canRecord ? (
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={onRecord}>
          Record this payment
        </Button>
      ) : null}
    </li>
  );
}

function SettlementRow({ s, onDelete }: { s: Settlement; onDelete: () => void }) {
  const gone = s.status === "deleted";
  return (
    <li className="flex min-h-11 flex-wrap items-start justify-between gap-3 border-b border-border py-2 text-sm last:border-b-0">
      <span className="grid min-w-0 gap-0.5">
        <span className={cn(gone && "text-muted-foreground line-through")}>
          {s.from_name} paid {s.to_name} <span className="tabular-nums">{formatPaise(s.amount_paise)}</span>
        </span>
        <span className="text-xs text-muted-foreground">
          {dayLabel(s.paid_on)}, {payModeLabel(s.payment_mode)}, recorded by {s.created_by_name}
          {s.note ? `. ${s.note}` : ""}
        </span>
        {gone ? (
          <span className="text-xs text-muted-foreground">
            Deleted by {s.deleted_by_name}: {s.delete_reason}
          </span>
        ) : null}
      </span>
      {s.can_delete ? (
        <Button type="button" variant="ghost" className="h-11 px-2 sm:h-9" aria-label={`Delete the payment from ${s.from_name} to ${s.to_name}`} onClick={onDelete}>
          Delete
        </Button>
      ) : null}
    </li>
  );
}

/**
 * Balances (Phase 9d): where each partner stands, the person's own first; the fewest payments that even everyone
 * out, each one recordable; and the payments made. Only expenses a partner paid count: when the company pays, nobody
 * owes anyone.
 */
export function BalancesView({ mayRecord }: { mayRecord: boolean }) {
  const data = useBalances();
  const remove = useDeleteSettlement();
  const [settling, setSettling] = useState<(SettleStart & { key: number }) | null>(null);
  const [deleting, setDeleting] = useState<Settlement | null>(null);
  const [reason, setReason] = useState("");

  if (data.isPending) return <BalancesSkeleton />;
  if (data.error) {
    return (
      <div className="grid gap-3">
        <p role="alert" className="text-sm text-danger">
          {errorMessage(data.error)}
        </p>
        <Button variant="outline" className="h-11 w-fit sm:h-9" onClick={() => void data.refetch()}>
          Try again
        </Button>
      </div>
    );
  }
  const { balances, payments, settlements, record_any } = data.data;
  const mine = balances.find((b) => b.me)?.partner_id ?? "";
  const canRecord = (p: { from_id: string; to_id: string }) => mayRecord && (record_any || p.from_id === mine || p.to_id === mine);
  const partners = balances.map((b) => ({ id: b.partner_id, name: b.name }));
  const open = (start: SettleStart) => setSettling({ ...start, key: Date.now() });

  if (balances.length === 0) {
    return (
      <div className="border border-border">
        <EmptyState icon={Scale} title="No balances yet" text="Balances appear once the partners are chosen and a partner pays an expense." />
      </div>
    );
  }
  return (
    <div className="grid gap-8">
      <section aria-labelledby="bal-where" className="grid gap-3">
        <h2 id="bal-where" className="font-display text-lg">
          Where everyone stands
        </h2>
        <p className="text-sm text-muted-foreground">Only expenses a partner paid count here. When the company pays, nobody owes anyone.</p>
        <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {balances.map((b) => (
            <BalanceCard key={b.partner_id} b={b} />
          ))}
        </ul>
      </section>

      <section aria-labelledby="bal-even" className="grid gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="bal-even" className="font-display text-lg">
            To even out
          </h2>
          {mayRecord ? (
            <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-9" onClick={() => open({ from: mine, to: "", amount: null })}>
              <Plus aria-hidden strokeWidth={1.5} />
              Record a payment
            </Button>
          ) : null}
        </div>
        {payments.length === 0 ? (
          <p className="text-sm text-muted-foreground">Everyone is square.</p>
        ) : (
          <ul aria-label="Payments that even everyone out">
            {payments.map((p) => (
              <PaymentRow key={`${p.from_id}-${p.to_id}`} p={p} canRecord={canRecord(p)} onRecord={() => open({ from: p.from_id, to: p.to_id, amount: p.amount_paise })} />
            ))}
          </ul>
        )}
        {mayRecord && !record_any ? <p className="text-xs text-muted-foreground">You record payments you made or received. The owner, admin or finance record the others.</p> : null}
      </section>

      <section aria-labelledby="bal-made" className="grid gap-3">
        <h2 id="bal-made" className="font-display text-lg">
          Payments made
        </h2>
        {settlements.length === 0 ? (
          <p className="text-sm text-muted-foreground">No payment between partners yet.</p>
        ) : (
          <ul aria-label="Payments made">
            {settlements.map((s) => (
              <SettlementRow key={s.id} s={s} onDelete={() => setDeleting(s)} />
            ))}
          </ul>
        )}
      </section>

      {settling ? (
        <SettleDialog key={settling.key} open partners={partners} start={settling} recordAny={record_any} mine={mine} onOpenChange={(o) => !o && setSettling(null)} />
      ) : null}
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(o) => {
          if (remove.isPending) return;
          if (!o) {
            setDeleting(null);
            setReason("");
            remove.reset();
          }
        }}
        title="Delete this payment?"
        description="The balances go back as if it was never made. It stays listed with the reason."
        confirmLabel="Delete payment"
        pendingLabel="Deleting"
        pending={remove.isPending}
        submitDisabled={reason.trim() === ""}
        destructive
        error={remove.error ? errorMessage(remove.error) : null}
        onConfirm={() => {
          if (!deleting) return;
          remove.mutate(
            { id: deleting.id, reason: reason.trim() },
            {
              onSuccess: () => {
                setDeleting(null);
                setReason("");
              },
            },
          );
        }}
      >
        <FormField id="settle-reason" label="Why it is deleted" hint="For example: recorded twice, or the payment bounced.">
          <Textarea {...fieldProps("settle-reason", undefined, true)} value={reason} maxLength={300} rows={2} onChange={(e) => setReason(e.target.value)} />
        </FormField>
      </ConfirmDialog>
    </div>
  );
}
