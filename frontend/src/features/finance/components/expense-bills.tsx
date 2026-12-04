"use client";

import { FileText, Image as ImageIcon, Paperclip } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type ExpenseBill, type WaitingBill, billUrl, useUploadBill } from "../api/expenses";

/** The most bills one expense keeps (the server's MaxBills). */
export const MAX_BILLS = 10;

type Props = {
  /** The saved expense's id, for opening its bills; null for a new expense. */
  expenseId: string | null;
  saved: ExpenseBill[];
  /** Bills checked and waiting for this save. */
  added: WaitingBill[];
  /** Saved bills to take off when saved. */
  removed: string[];
  onAdd: (bill: WaitingBill) => void;
  onDropAdded: (id: string) => void;
  onToggleRemove: (id: string) => void;
  onOpenOther: (expenseId: string) => void;
  /** Told while bills are still being added, so the expense is not saved without them. */
  onBusy: (busy: boolean) => void;
  editable: boolean;
  disabled: boolean;
  error?: string;
};

function BillIcon({ kind }: { kind: ExpenseBill["kind"] }) {
  const Icon = kind === "pdf" ? FileText : ImageIcon;
  return <Icon aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground" />;
}

/**
 * The bills on an expense (Phase 9c): a photo or a PDF each, added before the expense is saved and kept with it. A bill
 * taken off stays in the books (only this expense stops showing it). Opening one streams it through Mission Control.
 */
export function ExpenseBills({ expenseId, saved, added, removed, onAdd, onDropAdded, onToggleRemove, onOpenOther, onBusy, editable, disabled, error }: Props) {
  const upload = useUploadBill();
  const input = useRef<HTMLInputElement>(null);
  const [adding, setAdding] = useState(0);
  // Every file refused in one choice is named, not only the last.
  const [failed, setFailed] = useState<string[]>([]);
  // Closing the sheet stops what is still being sent (made here, not in render, so a remount gets a fresh one).
  const stop = useRef<AbortController | null>(null);
  useEffect(() => {
    stop.current = new AbortController();
    return () => stop.current?.abort();
  }, []);
  useEffect(() => onBusy(adding > 0), [adding, onBusy]);
  const kept = saved.length - removed.length + added.length;
  const full = kept + adding >= MAX_BILLS;

  // Each chosen file goes one after another, so the order on screen is the order chosen.
  const send = async (files: File[]) => {
    const room = Math.max(0, MAX_BILLS - kept - adding);
    setFailed(files.length > room ? [room === 0 ? `An expense keeps at most ${MAX_BILLS} bills.` : room === 1 ? "Only 1 more bill fits on this expense, so only the first was added." : `Only ${room} more bills fit on this expense, so the first ${room} were added.`] : []);
    for (const file of files.slice(0, room)) {
      const signal = stop.current?.signal;
      if (!signal || signal.aborted) return;
      setAdding((n) => n + 1);
      try {
        onAdd(await upload.mutateAsync({ file, signal }));
      } catch (e) {
        if (!signal.aborted) setFailed((all) => [...all, `${file.name}: ${errorMessage(e)}`]);
      } finally {
        setAdding((n) => n - 1);
      }
    }
  };

  return (
    <section aria-labelledby="exp-bills" className="grid gap-2">
      <h3 id="exp-bills" className="text-sm">
        Bills
      </h3>
      {saved.length === 0 && added.length === 0 && adding === 0 ? (
        <p className="text-sm text-muted-foreground">{editable ? "No bill yet. Add a photo or the PDF of the bill." : "No bill on this expense."}</p>
      ) : null}
      <ul className="grid" aria-label="Bills on this expense">
        {saved.map((b) => {
          const off = removed.includes(b.id);
          return (
            <li key={b.id} className="flex min-h-11 items-center gap-3 border-b border-border text-sm last:border-b-0">
              <BillIcon kind={b.kind} />
              <span className="min-w-0 flex-1">
                <span className={cn("block truncate", off && "text-muted-foreground line-through")}>{b.file_name}</span>
                <span className="block text-xs text-muted-foreground">{off ? "Taken off when saved. It stays in the books." : `Added by ${b.added_by_name}`}</span>
              </span>
              {expenseId && !off ? (
                <a href={billUrl(expenseId, b.id)} target="_blank" rel="noopener noreferrer" aria-label={`Open ${b.file_name}`} className="inline-flex h-11 items-center px-2 underline underline-offset-4 sm:h-9">
                  Open
                </a>
              ) : null}
              {editable ? (
                <Button type="button" variant="ghost" aria-label={`${off ? "Keep" : "Take off"} ${b.file_name}`} className="h-11 px-2 sm:h-9" disabled={disabled} onClick={() => onToggleRemove(b.id)}>
                  {off ? "Keep" : "Take off"}
                </Button>
              ) : null}
            </li>
          );
        })}
        {added.map((b) => (
          <li key={b.id} className="grid gap-1 border-b border-border py-2 text-sm last:border-b-0">
            <span className="flex min-h-9 items-center gap-3">
              <BillIcon kind={b.kind} />
              <span className="min-w-0 flex-1">
                <span className="block truncate">{b.file_name}</span>
                <span className="block text-xs text-muted-foreground">Added, kept when the expense is saved</span>
              </span>
              <Button type="button" variant="ghost" aria-label={`Take off ${b.file_name}`} className="h-11 px-2 sm:h-9" disabled={disabled} onClick={() => onDropAdded(b.id)}>
                Take off
              </Button>
            </span>
            {b.same_as ? (
              <span className="flex flex-wrap items-center gap-x-2 pl-7 text-xs text-muted-foreground">
                This file is already on the expense for {b.same_as.vendor_name}.
                <Button type="button" variant="link" className="h-9 px-0 text-xs" onClick={() => onOpenOther(b.same_as!.expense_id)}>
                  Open that expense
                </Button>
              </span>
            ) : null}
          </li>
        ))}
        {Array.from({ length: adding }, (_, i) => (
          <li key={`adding-${i}`} aria-label="Adding a bill" className="flex min-h-11 items-center gap-3 border-b border-border last:border-b-0">
            <Skeleton className="size-4" />
            <Skeleton className="h-3 w-[55%]" />
          </li>
        ))}
      </ul>
      {failed.length > 0 || error ? (
        <div role="alert" className="grid gap-1 text-xs text-danger">
          {failed.map((f) => (
            <p key={f}>{f}</p>
          ))}
          {error ? <p>{error}</p> : null}
        </div>
      ) : null}
      {editable ? (
        <div className="grid gap-1">
          <input
            ref={input}
            type="file"
            multiple
            accept="application/pdf,image/jpeg,image/png,image/webp"
            className="sr-only"
            tabIndex={-1}
            aria-hidden
            onChange={(e) => {
              const files = Array.from(e.target.files ?? []);
              e.target.value = "";
              void send(files);
            }}
          />
          <Button type="button" variant="outline" className="h-11 w-fit gap-2 px-4 sm:h-9" disabled={disabled || full} onClick={() => input.current?.click()}>
            <Paperclip aria-hidden strokeWidth={1.5} />
            Add a bill
          </Button>
          <p className="text-xs text-muted-foreground">{full ? `An expense keeps at most ${MAX_BILLS} bills.` : "A photo or the PDF. Photos are kept without the phone's location."}</p>
        </div>
      ) : null}
    </section>
  );
}
