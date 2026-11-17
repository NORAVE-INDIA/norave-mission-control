"use client";

import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { errorMessage } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import type { PriceRow } from "../api/schemas";
import { useCancelPrice, useEndSale, usePriceHistory } from "../api/variant-hooks";

export type PriceAction = { kind: "end-sale" | "cancel"; productId: string; variant: { id: string; label: string } };

/** Which history row an action is about: the sale running now, or the earliest scheduled row. */
export function findTarget(rows: readonly PriceRow[], kind: PriceAction["kind"]): PriceRow | null {
  if (kind === "end-sale") return rows.find((r) => r.status === "current" && r.kind === "sale") ?? null;
  return [...rows].filter((r) => r.status === "scheduled").sort((a, b) => a.starts_at.localeCompare(b.starts_at))[0] ?? null;
}

type Props = { action: PriceAction | null; onClose: () => void; onDone: (message: string) => void };

export function PriceActionDialog({ action, onClose, onDone }: Props) {
  return action ? <Body action={action} onClose={onClose} onDone={onDone} /> : null;
}

/** Ends the sale running now, or cancels the next scheduled price. The price rows have no ids on the product, so the history tells which one. */
function Body({ action, onClose, onDone }: { action: PriceAction; onClose: () => void; onDone: (m: string) => void }) {
  const history = usePriceHistory(action.variant.id, 1, 50);
  const end = useEndSale(action.productId);
  const cancel = useCancelPrice(action.productId);
  const [error, setError] = useState<string | null>(null);
  const target = history.data ? findTarget(history.data.items, action.kind) : null;
  const ending = action.kind === "end-sale";
  const pending = end.isPending || cancel.isPending;

  const go = () => {
    if (!target) return;
    const done = { onSuccess: () => { onDone(ending ? "The sale has ended." : "The scheduled change is cancelled."); onClose(); }, onError: (e: unknown) => setError(errorMessage(e)) };
    if (ending) end.mutate(target.id, done);
    else cancel.mutate(target.id, done);
  };

  const what = target ? `${formatPaise(target.price_paise)} from ${formatDateTime(new Date(target.starts_at))}` : "";
  return (
    <ConfirmDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={ending ? "End the sale now?" : "Cancel the scheduled change?"}
      description={history.isPending ? "Looking up the price." : target ? (ending ? `${action.variant.label} goes back to its regular price now. The sale (${what}) stays in the history.` : `The change to ${what} for ${action.variant.label} will not happen.`) : "There is nothing to change any more. It may already have been done."}
      confirmLabel={ending ? "End sale" : "Cancel change"}
      pendingLabel="Working"
      pending={pending}
      submitDisabled={!target}
      error={error ?? (history.isError ? errorMessage(history.error) : null)}
      destructive
      onConfirm={go}
    />
  );
}
