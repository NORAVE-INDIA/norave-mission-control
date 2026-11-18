"use client";

import { useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";

import { usePayments, useSwitchPayments } from "../api/hooks";
import type { PaymentsEngine } from "../api/schemas";
import { ENGINE_LABEL, engineOptions, storeLine, switchNotes, type SwitchRights } from "../lib/payments";

/**
 * The payments switch under the Razorpay keys: the store's own test checkout, Razorpay test or real payments.
 * Every move asks for a fresh code; real payments ask once more in plain words, because shoppers then pay.
 */
export function PaymentsSwitch({ rights }: { rights: SwitchRights }) {
  const payments = usePayments(true);
  const change = useSwitchPayments();
  const [confirmLive, setConfirmLive] = useState(false);

  const pick = (engine: PaymentsEngine) => {
    change.reset();
    if (engine === "razorpay_live") setConfirmLive(true);
    else change.mutate(engine);
  };

  return (
    <section aria-labelledby="payments-switch" className="flex flex-col gap-3 border-t border-border pt-4">
      <div className="flex flex-col gap-0.5">
        <h3 id="payments-switch" className="text-sm font-medium text-foreground">
          Payments
        </h3>
        <p className="text-xs text-muted-foreground">Which checkout shoppers get when they press Pay.</p>
      </div>
      {payments.isPending ? (
        <PaymentsSwitchSkeleton />
      ) : payments.isError ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(payments.error)}
        </p>
      ) : (
        <>
          <ChoiceToggle
            label="Payments"
            options={engineOptions(payments.data, rights)}
            value={payments.data.engine}
            onChange={pick}
            disabled={change.isPending}
            className="grid-cols-1 sm:grid-cols-3"
          />
          {switchNotes(payments.data, rights).map((n) => (
            <p key={n} className="text-xs text-muted-foreground">
              {n}
            </p>
          ))}
          <p className="text-xs text-muted-foreground">{storeLine(payments.data.engine)}</p>
          <p role="status" aria-live="polite" className={change.error && !confirmLive ? "text-sm text-danger" : "sr-only"}>
            {change.isPending ? "Switching" : change.error && !confirmLive ? errorMessage(change.error) : change.isSuccess ? `Payments now use ${ENGINE_LABEL[change.data.engine]}.` : ""}
          </p>
        </>
      )}
      <ConfirmDialog
        open={confirmLive}
        onOpenChange={(o) => !o && !change.isPending && setConfirmLive(false)}
        title="Turn on real payments?"
        description="From the next checkout, shoppers pay real money through Razorpay with the live keys, and their orders count as money in. You can switch back at any time."
        confirmLabel="Turn on real payments"
        pendingLabel="Turning on"
        pending={change.isPending}
        error={change.error ? errorMessage(change.error) : null}
        onConfirm={() => change.mutate("razorpay_live", { onSuccess: () => setConfirmLive(false) })}
      />
    </section>
  );
}

/** The three choices, shaped like the real switch while it loads. */
export function PaymentsSwitchSkeleton() {
  return (
    <div aria-hidden className="flex flex-col gap-3">
      <div className="grid grid-cols-1 gap-1 border border-border p-1 sm:grid-cols-3">
        {["w-[55%]", "w-[70%]", "w-[48%]"].map((w) => (
          <div key={w} className="flex min-h-11 flex-col justify-center gap-1.5 px-4 py-2">
            <Skeleton className={`h-3.5 ${w}`} />
            <Skeleton className="h-3 w-[65%]" />
          </div>
        ))}
      </div>
      <Skeleton className="h-3 w-[58%]" />
    </div>
  );
}
