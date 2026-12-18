"use client";

import { useRef, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { DateField, todayIst } from "@/components/shared/date-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PriceInput } from "@/components/shared/price-input";
import { PxSelect } from "@/components/shared/px-select";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useRecordSettlement } from "../api/expenses";
import { PAY_MODES } from "../lib/expense";

/** A payment to start from: who pays whom and how much (a suggested payment), or nothing for one typed in. */
export type SettleStart = { from: string; to: string; amount: number | null };

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  partners: { id: string; name: string }[];
  start: SettleStart;
  /** False for a partner without money rights: they record only payments they made or received. */
  recordAny: boolean;
  /** The person's own partner id, "" when they are not a partner. */
  mine: string;
};

/**
 * Records a payment from one partner to another (Phase 9d). It changes the balances at once and can be deleted with a
 * reason. A partner without money rights records only payments they made or received; the server checks it too.
 */
export function SettleDialog({ open, onOpenChange, partners, start, recordAny, mine }: Props) {
  const [from, setFrom] = useState(start.from);
  const [to, setTo] = useState(start.to);
  const [amount, setAmount] = useState<number | null>(start.amount);
  const [paidOn, setPaidOn] = useState(todayIst());
  const [mode, setMode] = useState("upi");
  const [note, setNote] = useState("");
  const record = useRecordSettlement();
  // A double tap records one payment: the second lands before the button says Recording.
  const sending = useRef(false);
  const err = record.error instanceof ApiError ? record.error : null;
  const fields = err?.fields ?? {};
  const items = partners.map((p) => ({ value: p.id, label: p.name }));
  // Said before sending: a partner without money rights is in every payment they record.
  const [notMine, setNotMine] = useState(false);
  const general = notMine
    ? "You record only payments you made or received. Choose yourself as who paid or who was paid."
    : record.error && Object.keys(fields).length === 0
      ? errorMessage(record.error)
      : null;
  return (
    <FormModal
      open={open}
      onOpenChange={(o) => !record.isPending && onOpenChange(o)}
      title="Record a payment"
      description={recordAny ? "A payment from one partner to another. The balances change at once." : "A payment you made to a partner, or one you received."}
      submitLabel="Record payment"
      savingLabel="Recording"
      pending={record.isPending}
      error={general}
      onSubmit={() => {
        if (!recordAny && from !== mine && to !== mine) {
          setNotMine(true);
          return;
        }
        setNotMine(false);
        if (sending.current) return;
        sending.current = true;
        record.mutate(
          { from_id: from, to_id: to, amount_paise: amount ?? 0, paid_on: paidOn, payment_mode: mode, note },
          {
            onSuccess: () => onOpenChange(false),
            onError: () => {
              sending.current = false;
            },
          },
        );
      }}
    >
      <fieldset disabled={record.isPending} className="grid gap-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="settle-from" label="Who paid" error={fields.from_id}>
            <PxSelect id="settle-from" value={from} onChange={setFrom} items={items} placeholder="Choose a partner" invalid={Boolean(fields.from_id)} className="h-11 sm:h-9" />
          </FormField>
          <FormField id="settle-to" label="Who was paid" error={fields.to_id}>
            <PxSelect id="settle-to" value={to} onChange={setTo} items={items} placeholder="Choose a partner" invalid={Boolean(fields.to_id)} className="h-11 sm:h-9" />
          </FormField>
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="settle-amount" label="Amount" error={fields.amount_paise}>
            <PriceInput id="settle-amount" value={amount} onChange={setAmount} aria-invalid={fields.amount_paise ? true : undefined} className="h-11 sm:h-9" />
          </FormField>
          <FormField id="settle-mode" label="Paid with" error={fields.payment_mode} className="sm:col-span-2">
            <ChoiceToggle label="Paid with" options={PAY_MODES} value={mode} onChange={setMode} describedBy={fields.payment_mode ? "settle-mode-error" : undefined} className="grid-cols-2 sm:grid-cols-3" />
          </FormField>
        </div>
        <FormField id="settle-day" label="Day it was paid" error={fields.paid_on}>
          <DateField id="settle-day" label="Day it was paid" value={paidOn} max={todayIst()} onChange={setPaidOn} invalid={Boolean(fields.paid_on)} />
        </FormField>
        <FormField id="settle-note" label="Note" error={fields.note}>
          <Textarea {...fieldProps("settle-note", fields.note)} value={note} maxLength={300} rows={2} onChange={(e) => setNote(e.target.value)} />
        </FormField>
      </fieldset>
    </FormModal>
  );
}
