"use client";

import { Banknote, CircleCheck, Repeat2, Undo2 } from "lucide-react";
import { useId, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { FormModal } from "@/components/shared/form-modal";
import { LetterCount } from "@/components/shared/letter-count";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { formatPaise } from "@/lib/money";

import { type SettleBody, useSettleReturn } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";
import { type Done, type Errors, errorsOf, FieldNote } from "./order-parts";

/** Settle a return (5b5): once every piece is checked in, each piece is refunded, sent in the size held for it on an
 * exchange order with nothing to pay, or, when it did not come back fine, sent back to the shopper with the reason.
 * The people who pack and send settle; a refund is for owners and admins with a fresh code. Settling again finishes
 * what did not go through, never twice. The server checks every rule again. */

const BUTTON = "h-11 px-4 sm:h-9";
/** The most letters the reason a piece is sent back takes (the store's limit). */
const MAX_REASON = 500;
type Request = OrderDetail["returns"][number];
type Piece = Request["pieces"][number];
type Outcome = SettleBody["lines"][number]["outcome"];

const pieceName = (p: Piece) => [p.name, p.size, p.colour].filter(Boolean).join(", ");
const fineOf = (p: Piece) => p.checks.filter((c) => c.fine).reduce((n, c) => n + c.quantity, 0);

/** Why each outcome is not open to a piece ("" when it is), as the server rules it: a new size only for a piece that
 * asked for one and came back fine; sent back only when none of it came back fine; a refund always, for the people
 * who refund. */
export function allowed(p: Piece, mayRefund: boolean): Record<Outcome, string> {
  const fine = fineOf(p);
  return {
    refund: mayRefund ? "" : "Only owners and admins refund.",
    new_size: p.reason !== "size" || !p.new_size ? "No other size was asked for." : fine < p.quantity ? "It did not come back fine." : "",
    send_back: fine > 0 ? "It came back fine." : "",
  };
}

/** The outcome a piece starts on: the new size when it can go, sent back when it came back not fine, else a refund. */
export function firstChoice(p: Piece, mayRefund: boolean): Outcome | "" {
  const why = allowed(p, mayRefund);
  if (!why.new_size) return "new_size";
  if (!why.send_back) return "send_back";
  return why.refund ? "" : "refund";
}

/** Every piece of the request is checked in, so it can be settled. */
export const readyToSettle = (r: Request) => r.state === "arrived" && r.pieces.length > 0 && r.pieces.every((p) => p.left === 0);

/** A settled request whose refund has not gone through, or whose credit note is still to make: settling it again
 * finishes it. A test order has no invoice, so it needs no credit note. */
export function toFinish(order: OrderDetail, r: Request): boolean {
  if (!["refunded", "exchanged", "settled"].includes(r.state)) return false;
  if (r.refund === "pending" || r.refund === "failed") return true;
  const credits = r.pieces.some((p) => p.outcome === "refund" || p.outcome === "new_size");
  return credits && order.invoice?.status === "issued" && !order.invoice.credit_notes.some((c) => c.return_number === r.number);
}

/** What settling did, in a sentence for the team. */
export function doneText(number: string, out: { refund_paise: number; refund: string; exchange_number: string; credit_note: string }): string {
  const parts = [`${number} is settled and the shopper is emailed.`];
  if (out.refund_paise > 0) parts.push(out.refund === "processed" ? `${formatPaise(out.refund_paise)} is refunded.` : `The refund of ${formatPaise(out.refund_paise)} is on its way.`);
  if (out.exchange_number) parts.push(`Exchange order ${out.exchange_number} is ready to pack and send.`);
  if (out.credit_note) parts.push(`Credit note ${out.credit_note} is made.`);
  return parts.join(" ");
}

function SettleForm({ order, request, onClose, onDone }: { order: OrderDetail; request: Request; onClose: () => void; onDone: Done }) {
  const id = useId();
  const { can } = useSession();
  const mayRefund = can("orders.refund");
  const [choice, setChoice] = useState<Record<string, Outcome | "">>(() => Object.fromEntries(request.pieces.map((p) => [p.line, firstChoice(p, mayRefund)])));
  const [reason, setReason] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const settle = useSettleReturn();
  const outcomes = request.pieces.map((p) => choice[p.line]);
  const sendBack = outcomes.includes("send_back");
  const refund = outcomes.includes("refund");
  const submit = () => {
    setErrors({});
    const bad: Errors = {};
    for (const p of request.pieces) if (!choice[p.line]) bad[p.line] = "Only owners and admins can settle this piece, with a refund.";
    if (sendBack && reason.trim().length < 3) bad.send_back_reason = "Say why it is sent back, in words the shopper reads.";
    if (Object.keys(bad).length > 0) {
      setErrors(bad);
      return;
    }
    const body: SettleBody = { lines: request.pieces.map((p) => ({ line: p.line, outcome: choice[p.line] as Outcome })), send_back_reason: sendBack ? reason.trim() : "" };
    settle.mutate(
      { id: order.id, number: request.number, body, refund },
      {
        onSuccess: (out) => {
          onClose();
          onDone(doneText(request.number, out));
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && onClose()}
      title={`Settle ${request.number}`}
      description={`Choose what happens to each piece. The shopper is emailed, and it cannot be undone.${refund ? " A refund asks for your code." : ""}`}
      submitLabel="Settle the request"
      savingLabel="Settling"
      pending={settle.isPending}
      error={errors.form || errors.lines}
      onSubmit={submit}
    >
      {request.pieces.map((p) => {
        const why = allowed(p, mayRefund);
        const fine = fineOf(p);
        const came = fine === p.quantity ? "came back fine" : fine === 0 ? "did not come back fine" : `${fine} of ${p.quantity} came back fine`;
        return (
          <div key={p.line} className="grid gap-1.5">
            <p className="text-sm text-foreground">
              {pieceName(p)}, {p.quantity === 1 ? "1 piece" : `${p.quantity} pieces`}, {came}
            </p>
            <ChoiceToggle
              label={`What happens to ${pieceName(p)}`}
              value={choice[p.line] || ("" as Outcome)}
              onChange={(v) => setChoice((c) => ({ ...c, [p.line]: v }))}
              disabled={settle.isPending}
              className="grid-cols-1 sm:grid-cols-3"
              options={[
                { value: "refund", label: "Refund", description: why.refund || "Its money goes back", disabled: !!why.refund, icon: Banknote },
                { value: "new_size", label: "Send the new size", description: why.new_size || `Size ${p.new_size}, nothing to pay`, disabled: !!why.new_size, icon: Repeat2 },
                { value: "send_back", label: "Send it back", description: why.send_back || "At our cost, with why", disabled: !!why.send_back, icon: Undo2 },
              ]}
            />
            {errors[p.line] ? (
              <p role="alert" className="text-xs text-danger">
                {errors[p.line]}
              </p>
            ) : null}
          </div>
        );
      })}
      {sendBack ? (
        <div className="grid gap-1.5">
          <Label htmlFor={`${id}-r`}>Why it is sent back</Label>
          <Textarea
            id={`${id}-r`}
            value={reason}
            maxLength={MAX_REASON}
            disabled={settle.isPending}
            aria-invalid={!!errors.send_back_reason}
            aria-describedby={`${id}-rn`}
            onChange={(e) => setReason(e.target.value)}
          />
          <FieldNote id={`${id}-rn`} error={errors.send_back_reason} hint="The shopper reads this. Calm and clear, for example: the boots have been worn outside, so they come back to you." />
          <LetterCount n={reason.length} max={MAX_REASON} />
        </div>
      ) : null}
    </FormModal>
  );
}

/** The settle step of a request: the button once every piece is checked in, or the button that finishes a settled
 * request; for everyone else, who may. */
export function ReturnSettlePart({ order, request, onDone }: { order: OrderDetail; request: Request; onDone: Done }) {
  const { can } = useSession();
  const [open, setOpen] = useState(false);
  const [problem, setProblem] = useState("");
  const settle = useSettleReturn();
  const ready = readyToSettle(request);
  const finish = toFinish(order, request);
  if (!ready && !finish) return null;
  // A refund not through yet is sent again, so finishing it is for the people who refund.
  const moneyLeft = request.refund === "pending" || request.refund === "failed";
  if (!can("orders.fulfil") || (moneyLeft && !can("orders.refund"))) {
    return (
      <p className="text-sm text-muted-foreground">
        {moneyLeft ? "Only owners and admins send a refund again." : "Only owners, admins and operations settle a return. A refund is for owners and admins."}
      </p>
    );
  }
  if (ready) {
    // A piece only a refund can settle (a damaged piece that came back fine) waits for the people who refund.
    if (!can("orders.refund") && request.pieces.some((p) => !firstChoice(p, false))) {
      return <p className="text-sm text-muted-foreground">Only owners and admins settle this request, because a piece of it can only be refunded.</p>;
    }
    return (
      <>
        <div className="flex flex-wrap gap-2">
          <Button type="button" className={BUTTON} onClick={() => setOpen(true)}>
            <CircleCheck aria-hidden className="size-4" strokeWidth={1.5} />
            Settle
          </Button>
        </div>
        {open ? <SettleForm order={order} request={request} onClose={() => setOpen(false)} onDone={onDone} /> : null}
      </>
    );
  }
  const again = () => {
    setProblem("");
    const body: SettleBody = {
      lines: request.pieces.filter((p) => p.outcome).map((p) => ({ line: p.line, outcome: p.outcome as Outcome })),
      send_back_reason: request.send_back_reason,
    };
    settle.mutate(
      { id: order.id, number: request.number, body, refund: moneyLeft },
      { onSuccess: (out) => onDone(doneText(request.number, out)), onError: (err) => setProblem(errorsOf(err).form || "That did not go through. Try again.") },
    );
  };
  return (
    <div className="grid gap-2">
      <p className="text-sm text-muted-foreground">
        {moneyLeft ? "Its refund has not gone through yet." : "Its credit note is not made yet."} Finishing it never refunds or sends anything twice.
      </p>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" className={BUTTON} disabled={settle.isPending} onClick={again}>
          <CircleCheck aria-hidden className="size-4" strokeWidth={1.5} />
          {settle.isPending ? "Finishing" : moneyLeft ? "Send the refund again" : "Finish settling"}
        </Button>
      </div>
      {problem ? (
        <p role="alert" className="text-sm text-danger">
          {problem}
        </p>
      ) : null}
    </div>
  );
}
