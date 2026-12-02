"use client";

import { useId, useRef, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/lib/api/client";

import { useDispatchMany, useMatchTracking, usePrintTogether } from "../api/hooks";
import type { TrackingMatch } from "../api/schemas";
import { MAX_TOGETHER } from "./pack-together";

/** The largest file read: a whole day's Shiprocket report fits well within it. */
const MAX_FILE = 512 * 1024;

/** Batch day (13b-4c): Shiprocket's tracking numbers back. Paste lines of order number and tracking number, or choose
 * the file Shiprocket gives, then Match: each order is shown with its tracking number, or why it cannot go. Dispatch
 * then sends the matched ones with Shiprocket, each as Dispatch on its page does (the shopper is emailed). */

type Step = { kind: "ask" } | { kind: "matched"; rows: TrackingMatch[] } | { kind: "done"; sent: string[]; failed: { number: string; message: string }[] };

export function TrackingBack() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <div className="mb-3 flex justify-end">
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => setOpen(true)}>
          Tracking numbers from Shiprocket
        </Button>
      </div>
      {open ? <TrackingDialog onClose={() => setOpen(false)} /> : null}
    </>
  );
}

function TrackingDialog({ onClose }: { onClose: () => void }) {
  const id = useId();
  const fileRef = useRef<HTMLInputElement>(null);
  const [text, setText] = useState("");
  const [step, setStep] = useState<Step>({ kind: "ask" });
  const [fileError, setFileError] = useState<string | null>(null);
  const match = useMatchTracking();
  const dispatch = useDispatchMany();
  const pending = match.isPending || dispatch.isPending;
  const ready = step.kind === "matched" ? step.rows.filter((r) => r.ok) : [];
  const readFile = async (input: HTMLInputElement) => {
    const f = input.files?.[0];
    input.value = ""; // the same file chosen again is read again
    if (!f) return;
    if (f.size > MAX_FILE) {
      setFileError("That file is larger than one day of orders. Split it and choose each part.");
      return;
    }
    setFileError(null);
    setText(await f.text());
  };
  const submit = () => {
    if (step.kind === "ask") {
      match.mutate(text, { onSuccess: (out) => setStep({ kind: "matched", rows: out.orders }) });
    } else if (step.kind === "matched") {
      // At most 50 go in one ask; a longer report is sent in turns, one after the other.
      const items = ready.map((r) => ({ id: r.id ?? "", version: r.version ?? 0, tracking: r.tracking }));
      void (async () => {
        const results: { id: string; dispatched: boolean; message?: string }[] = [];
        for (let i = 0; i < items.length; i += MAX_TOGETHER) {
          try {
            results.push(...(await dispatch.mutateAsync(items.slice(i, i + MAX_TOGETHER))).orders);
          } catch {
            break; // the error shows in the dialog; what went before is kept below
          }
        }
        const sentIds = new Set(results.filter((o) => o.dispatched).map((o) => o.id));
        const failed = ready.filter((r) => !sentIds.has(r.id ?? "")).map((r) => ({ number: r.number, message: results.find((o) => o.id === r.id)?.message ?? "Not sent. Match again to try it." }));
        if (results.length > 0) setStep({ kind: "done", sent: [...sentIds], failed });
      })();
    } else {
      onClose();
    }
  };
  const error = match.error ?? dispatch.error;
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && !pending && onClose()}
      title="Tracking numbers from Shiprocket"
      description="Upload the file Shiprocket gives after booking, or paste one order number and its tracking number per line."
      submitLabel={step.kind === "ask" ? "Match" : step.kind === "matched" ? (ready.length === 1 ? "Dispatch 1 order" : `Dispatch ${ready.length} orders`) : "Done"}
      savingLabel={step.kind === "ask" ? "Matching" : "Dispatching"}
      pending={pending}
      submitDisabled={step.kind === "ask" ? text.trim() === "" : step.kind === "matched" ? ready.length === 0 : false}
      error={error ? errorMessage(error) : null}
      onSubmit={submit}
    >
      {step.kind === "ask" ? (
        <div className="grid gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor={`${id}-text`}>Order numbers and tracking numbers</Label>
            <Textarea id={`${id}-text`} value={text} onChange={(e) => setText(e.target.value)} disabled={pending} placeholder={"NRV-1001 SR1234567890\nNRV-1002 SR1234567891"} className="min-h-32 font-mono text-sm" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <input ref={fileRef} type="file" accept=".csv,text/csv" className="sr-only" tabIndex={-1} aria-hidden onChange={(e) => void readFile(e.currentTarget)} />
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={pending} onClick={() => fileRef.current?.click()}>
              Choose Shiprocket&apos;s file
            </Button>
            <span className="text-xs text-muted-foreground">Its rows fill the box above; nothing changes until you dispatch.</span>
          </div>
          {fileError ? <p role="alert" className="text-sm text-danger">{fileError}</p> : null}
        </div>
      ) : step.kind === "matched" ? (
        <ul aria-label="Matched orders" className="grid max-h-72 gap-1 overflow-y-auto">
          {step.rows.map((r, i) => (
            <li key={`${i}-${r.number}`} className="flex flex-wrap items-baseline justify-between gap-x-3 border-b border-border py-2 text-sm last:border-b-0">
              <span className="font-medium text-foreground tabular-nums">{r.number}</span>
              {r.ok ? <span className="font-mono text-xs text-muted-foreground">{r.tracking}</span> : <span className="text-danger">{r.message}</span>}
            </li>
          ))}
        </ul>
      ) : (
        <div role="status" className="grid gap-2 text-sm">
          <p className="text-foreground">{step.sent.length === 1 ? "1 order dispatched with Shiprocket." : `${step.sent.length} orders dispatched with Shiprocket.`} Each shopper is emailed their tracking.</p>
          {step.sent.length > 0 ? <HandoverButton ids={step.sent} /> : null}
          {step.failed.length > 0 ? (
            <ul aria-label="Not dispatched" className="grid gap-1">
              {step.failed.map((f) => (
                <li key={f.number}>
                  <span className="font-medium tabular-nums">{f.number}</span> <span className="text-muted-foreground">{f.message}</span>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      )}
    </FormModal>
  );
}

/** The courier's handover list for the orders just dispatched, signed when the parcels are collected (13b-4d). */
export function HandoverButton({ ids }: { ids: string[] }) {
  const print = usePrintTogether();
  return (
    <div className="grid gap-1">
      <Button type="button" variant="outline" className="h-11 w-fit px-4 sm:h-9" disabled={print.isPending} onClick={() => print.mutate({ what: "handover", ids })}>
        {print.isPending ? "Preparing" : "Print the handover list"}
      </Button>
      {print.error ? <p role="alert" className="text-sm text-danger">{errorMessage(print.error)}</p> : null}
    </div>
  );
}
