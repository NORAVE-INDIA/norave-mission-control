"use client";

import { Check, Truck } from "lucide-react";
import { useRef, useState } from "react";

import { BUTTON, Section } from "@/components/shared/form-bits";
import { PriceInput } from "@/components/shared/price-input";
import { LabelRow, type Restore } from "@/components/shared/restore-default";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type EwaySettings, useEwaySettings, useSaveEway } from "../api/eway";

const TEXT = "A parcel worth more than this, GST included, needs an e-way bill before it ships. Invoices, orders and purchase orders say when.";

/** Restore for a limit: the law's amount, shown and compared as rupees (a legal default, unlike other amounts). */
function restoreOf(paise: number | null, s: EwaySettings, set: (p: number) => void, disabled: boolean): Restore | undefined {
  if (!s.can_change) return undefined;
  return { value: formatPaise(s.default_paise), current: paise === null ? "" : formatPaise(paise), onRestore: () => set(s.default_paise), disabled, amount: true };
}

type Limit = { id: string; key: "between_paise" | "within_paise"; label: string; hint: string; paise: number | null; set: (p: number | null) => void };

function LimitsForm({ s, save, onStale }: { s: EwaySettings; save: ReturnType<typeof useSaveEway>; onStale: () => void }) {
  const [between, setBetween] = useState<number | null>(s.between_paise);
  const [within, setWithin] = useState<number | null>(s.within_paise);
  // A double tap sends one save.
  const saving = useRef(false);
  const err = save.error instanceof ApiError ? save.error : null;
  const fields = err?.fields ?? {};
  const locked = !s.can_change || save.isPending;
  const changed = between !== s.between_paise || within !== s.within_paise;
  const ready = between !== null && within !== null && between >= 100 && within >= 100;
  const limits: Limit[] = [
    { id: "eway-between", key: "between_paise", label: "Between states", hint: between === s.default_paise ? "The law's limit." : `The law's limit is ${formatPaise(s.default_paise)}.`, paise: between, set: setBetween },
    { id: "eway-within", key: "within_paise", label: "Within the home state", hint: "Each state notifies its own. Check it with the CA.", paise: within, set: setWithin },
  ];

  const submit = () => {
    if (saving.current || !ready) return;
    saving.current = true;
    save.mutate(
      { between_paise: between, within_paise: within, version: s.version },
      {
        onSettled: () => (saving.current = false),
        // Someone else saved first: show theirs.
        onError: (e) => {
          if (e instanceof ApiError && e.code === "STALE_VERSION") onStale();
        },
      },
    );
  };

  return (
    <div className="grid gap-4">
      <div className="grid gap-4 md:grid-cols-2">
        {limits.map((l) => (
          <div key={l.id} className="grid min-w-0 content-start gap-1.5">
            <LabelRow htmlFor={l.id} label={l.label} restore={restoreOf(l.paise, s, l.set, locked)} />
            <PriceInput
              id={l.id}
              value={l.paise}
              disabled={locked}
              aria-invalid={Boolean(fields[l.key]) || undefined}
              onChange={(p) => {
                if (save.error) save.reset();
                l.set(p);
              }}
            />
            <p className={cn("text-xs", fields[l.key] ? "text-danger" : "text-muted-foreground")}>{fields[l.key] || l.hint}</p>
          </div>
        ))}
      </div>
      {save.error && !Object.keys(fields).length ? (
        <p role="alert" className="text-sm text-danger">
          {err?.code === "STALE_VERSION" ? "Someone changed the limits since this page opened. It now shows theirs; look again, then save." : `That did not save. ${errorMessage(save.error)}`}
        </p>
      ) : null}
      <div className="flex flex-wrap items-center gap-3">
        {s.can_change ? (
          <Button type="button" className={cn(BUTTON, "gap-2")} disabled={save.isPending || !changed || !ready} onClick={submit}>
            <Check aria-hidden strokeWidth={1.5} />
            {save.isPending ? "Saving" : "Save limits"}
          </Button>
        ) : (
          <span className="text-sm text-muted-foreground">Only the owner changes these limits.</span>
        )}
        {s.updated_by_name ? (
          <span className="text-xs text-muted-foreground">
            Last changed by {s.updated_by_name}, {formatStamp(s.updated_at)}
          </span>
        ) : null}
      </div>
    </div>
  );
}

/** E-way bill limits on Seller details (Phase 13e): read by everyone who sees Seller details, changed by the owner. */
export function EwayLimits() {
  const q = useEwaySettings();
  // Kept here, above the form drawn afresh for each version, so "someone changed the limits" stays on screen.
  const save = useSaveEway();
  return (
    <Section title="E-way bills" icon={Truck} text={TEXT}>
      {q.isPending ? (
        <div aria-busy aria-label="Loading" className="grid gap-4 md:grid-cols-2">
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-full" />
        </div>
      ) : q.data ? (
        <LimitsForm key={q.data.version} s={q.data} save={save} onStale={() => void q.refetch()} />
      ) : (
        <p role="alert" className="text-sm text-danger">
          The limits did not load. {errorMessage(q.error)}
        </p>
      )}
    </Section>
  );
}
