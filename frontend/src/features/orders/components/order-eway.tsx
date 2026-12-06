"use client";

import { Check, PenLine, Truck, X } from "lucide-react";
import { useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useSession } from "@/features/auth/components/session-provider";
import { useSetOrderEway } from "@/features/finance/api/eway";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import type { OrderDetail } from "../api/schemas";

const BUTTON = "h-11 px-4 sm:h-9";

/** Typing the number, for whoever packs orders. */
function NumberForm({ orderId, kept, onDone, onCancel }: { orderId: string; kept: string; onDone: () => void; onCancel?: () => void }) {
  const [text, setText] = useState(kept);
  const set = useSetOrderEway(orderId);
  // A double tap sends one save.
  const saving = useRef(false);
  const digits = text.replace(/\s/g, "");
  const ready = /^[0-9]{12}$/.test(digits) && digits !== kept;
  const err = set.error instanceof ApiError ? set.error.fields?.number : undefined;
  const note = err ?? (set.error ? `That did not save. ${errorMessage(set.error)}` : "12 digits, from the e-way bill portal or Shiprocket.");
  const id = `eway-${orderId}`;

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (saving.current || !ready) return;
    saving.current = true;
    set.mutate(digits, { onSettled: () => (saving.current = false), onSuccess: onDone });
  };

  return (
    <form onSubmit={submit} className="grid gap-1.5">
      <Label htmlFor={id}>E-way bill number</Label>
      <div className="flex flex-wrap gap-2">
        <Input
          id={id}
          value={text}
          inputMode="numeric"
          autoComplete="off"
          maxLength={14}
          disabled={set.isPending}
          aria-invalid={Boolean(set.error) || undefined}
          aria-describedby={`${id}-note`}
          onChange={(e) => {
            if (set.error) set.reset();
            setText(e.target.value);
          }}
          className="h-11 w-full font-mono tabular-nums sm:h-9 sm:w-48"
        />
        <Button type="submit" className={cn(BUTTON, "gap-2")} disabled={set.isPending || !ready}>
          <Check aria-hidden strokeWidth={1.5} />
          {set.isPending ? "Saving" : "Keep number"}
        </Button>
        {onCancel ? (
          <Button type="button" variant="ghost" className={cn(BUTTON, "gap-2")} disabled={set.isPending} onClick={onCancel}>
            <X aria-hidden strokeWidth={1.5} />
            Cancel
          </Button>
        ) : null}
      </div>
      <p id={`${id}-note`} role={set.error ? "alert" : undefined} className={cn("text-xs", set.error ? "text-danger" : "text-muted-foreground")}>
        {note}
      </p>
    </form>
  );
}

/**
 * The e-way bill line on an order (Phase 13e): its invoice is over the limit, so the parcel needs an e-way bill before
 * it ships. Whoever packs types its number here; the rest see whether it is in.
 */
export function EwayPart({ order }: { order: OrderDetail }) {
  const { can } = useSession();
  const [changing, setChanging] = useState(false);
  const kept = order.eway?.number ?? "";
  const mayType = can("orders.fulfil");

  return (
    <div className="grid gap-2 border-l-2 border-foreground pl-3">
      <p className="flex items-center gap-2 text-sm text-foreground">
        <Truck aria-hidden className="size-4 shrink-0" strokeWidth={1.5} />
        Needs an e-way bill before it ships
      </p>
      {kept && !changing ? (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <p className="text-sm text-foreground">
            Number <span className="font-mono">{kept}</span>
            {order.eway?.entered_at ? (
              <span className="text-xs text-muted-foreground">
                , by {order.eway.entered_by_name}, {formatStamp(order.eway.entered_at)}
              </span>
            ) : null}
          </p>
          {mayType ? (
            <Button type="button" variant="ghost" className={cn(BUTTON, "gap-2 px-2")} onClick={() => setChanging(true)}>
              <PenLine aria-hidden strokeWidth={1.5} />
              Change
            </Button>
          ) : (
            <span className="text-xs text-muted-foreground">Only owners, admins and operations change it.</span>
          )}
        </div>
      ) : mayType ? (
        <NumberForm orderId={order.id} kept={kept} onDone={() => setChanging(false)} onCancel={kept ? () => setChanging(false) : undefined} />
      ) : (
        <p className="text-xs text-muted-foreground">Its number is not in yet. Whoever packs orders types it here.</p>
      )}
    </div>
  );
}
