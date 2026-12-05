"use client";

import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";

import { type BillReading, type WaitingBill, useReadBill, useUploadBill } from "../api/expenses";

type Props = {
  /** The bill, kept as on any expense, as soon as it is checked. */
  onBill: (bill: WaitingBill) => void;
  /** What was read from it, every field checked on the server. */
  onRead: (reading: BillReading) => void;
  disabled?: boolean;
  /** Told while a bill is being sent or read, so the expense is not saved without it. */
  onBusy?: (busy: boolean) => void;
};

/**
 * Scan a bill (Phase 9e2): the phone's camera opens (a photo can be picked on a computer), the bill is kept as on any
 * expense, then read. A bill that cannot be read stays on the expense and the reason is said; typing still works.
 * Closing the sheet stops what is still being sent.
 */
export function ScanBill({ onBill, onRead, disabled, onBusy }: Props) {
  const input = useRef<HTMLInputElement>(null);
  const upload = useUploadBill();
  const read = useReadBill();
  const [stage, setStage] = useState<"idle" | "sending" | "reading">("idle");
  const [problem, setProblem] = useState<string | null>(null);
  const stop = useRef<AbortController | null>(null);
  useEffect(() => {
    stop.current = new AbortController();
    return () => stop.current?.abort();
  }, []);
  useEffect(() => onBusy?.(stage !== "idle"), [stage, onBusy]);
  // Taken away mid-scan (the key removed meanwhile), it must not leave the sheet waiting for good.
  useEffect(() => () => onBusy?.(false), [onBusy]);

  const take = async (file: File) => {
    const signal = stop.current?.signal;
    if (!signal) return;
    setProblem(null);
    setStage("sending");
    try {
      const bill = await upload.mutateAsync({ file, signal });
      onBill(bill);
      setStage("reading");
      onRead(await read.mutateAsync({ id: bill.id, signal }));
    } catch (e) {
      if (!signal.aborted) setProblem(errorMessage(e));
    } finally {
      if (!signal.aborted) setStage("idle");
    }
  };

  return (
    <div className="grid gap-2">
      <input
        ref={input}
        type="file"
        accept="image/jpeg,image/png,image/webp"
        capture="environment"
        className="sr-only"
        tabIndex={-1}
        aria-hidden
        onChange={(e) => {
          const file = e.target.files?.[0];
          e.target.value = "";
          if (file) void take(file);
        }}
      />
      <Button type="button" variant="outline" className="h-11 w-fit sm:h-9" disabled={disabled || stage !== "idle"} onClick={() => input.current?.click()}>
        {stage === "sending" ? "Adding the bill" : stage === "reading" ? "Reading the bill" : "Scan a bill"}
      </Button>
      <p role="status" aria-live="polite" className="text-xs text-muted-foreground">
        {problem ? (
          <span className="text-danger">{problem}</span>
        ) : stage === "reading" ? (
          "Reading the amount, the seller and the date. Check them before saving."
        ) : stage === "idle" ? (
          "A photo of the bill fills the amount, the seller, the date and the GST."
        ) : null}
      </p>
    </div>
  );
}
