"use client";

import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { type PO, useReceivePO } from "../api/purchase-orders";
import { piecesOf, sizeName } from "./po-lines";

type Props = { po: PO; onClose: () => void; onDone: (po: PO, said: string) => void };

/**
 * Receive (12b1): the pieces that came in, per size, into stock in one save. Each size starts at what is still to come;
 * a size left at 0 is not taken. More than ordered is asked about before it goes in. The save keeps one key across
 * retries, so a lost answer never adds the pieces twice.
 */
export function POReceive({ po, onClose, onDone }: Props) {
  const receive = useReceivePO();
  const [key] = useState(() => crypto.randomUUID());
  const [counts, setCounts] = useState<Record<string, string>>(() =>
    Object.fromEntries(po.lines.map((l) => [l.variant_id, String(Math.max(l.quantity - l.received, 0))])),
  );
  const err = receive.error instanceof ApiError ? receive.error : null;
  const over = err?.code === "OVER_ORDERED";
  const lines = po.lines.map((l) => ({ variant_id: l.variant_id, quantity: piecesOf(counts[l.variant_id] ?? "") })).filter((l) => l.quantity > 0);
  const send = (yes: boolean) =>
    receive.mutate(
      { id: po.id, key, lines, over: yes },
      { onSuccess: (x) => onDone(x, x.state === "received" ? `Every piece of ${x.number} is in stock.` : `${lines.reduce((n, l) => n + l.quantity, 0)} pieces of ${x.number} are in stock.`) },
    );

  return (
    <ConfirmDialog
      open
      onOpenChange={(o) => !o && !receive.isPending && onClose()}
      title={`Receive ${po.number}`}
      description="Count what came in. It goes into stock now, as ready to ship."
      confirmLabel={over ? "Take them in anyway" : "Bring into stock"}
      pendingLabel="Bringing in"
      pending={receive.isPending}
      submitDisabled={lines.length === 0}
      error={err && !err.fields ? errorMessage(err) : over ? err?.message ?? null : null}
      onConfirm={() => send(over)}
    >
      <ul aria-label="Pieces that came in" className="grid">
        {po.lines.map((l, i) => {
          const id = `po-rcv-${i}`;
          const left = Math.max(l.quantity - l.received, 0);
          const problem = err?.fields?.[`lines.${lines.findIndex((x) => x.variant_id === l.variant_id)}`];
          return (
            <li key={l.variant_id} className="grid gap-1 border-b border-border py-2 last:border-b-0">
              <label htmlFor={id} className="flex items-center justify-between gap-3 text-sm">
                <span className="grid min-w-0">
                  <span className="truncate">{sizeName(l)}</span>
                  <span className="text-xs text-muted-foreground tabular-nums">
                    {l.received} of {l.quantity} in, {left} to come
                  </span>
                </span>
                <Input
                  id={id}
                  inputMode="numeric"
                  maxLength={5}
                  value={counts[l.variant_id] ?? ""}
                  disabled={receive.isPending}
                  aria-invalid={problem ? true : undefined}
                  aria-describedby={problem ? `${id}-error` : undefined}
                  onChange={(e) => {
                    if (receive.error) receive.reset();
                    setCounts((c) => ({ ...c, [l.variant_id]: e.target.value.replace(/[^\d]/g, "") }));
                  }}
                  className="h-11 w-24 shrink-0 text-right tabular-nums sm:h-9"
                />
              </label>
              {problem ? (
                <p id={`${id}-error`} role="alert" className="text-xs text-danger">
                  {problem}
                </p>
              ) : null}
            </li>
          );
        })}
      </ul>
    </ConfirmDialog>
  );
}
