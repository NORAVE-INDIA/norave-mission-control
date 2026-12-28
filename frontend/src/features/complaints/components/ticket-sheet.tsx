"use client";

import Link from "next/link";
import { useId, useState } from "react";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { NewsPart } from "@/features/news/components/news-bits";
import { FormModal } from "@/components/shared/form-modal";
import { Button } from "@/components/ui/button";
import { LabelRow } from "@/components/shared/restore-default";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { TestMark } from "@/features/orders/components/order-parts";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateIst, formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import { useTicket, useTicketAction } from "../api/hooks";
import { replyFacts } from "../lib/reply-facts";
import { TOPIC_WORDS, type TicketDetail, clockText, ticketStateText } from "../api/schemas";
import { ClockMark } from "./clock-mark";

const BUTTON = "h-11 px-4 sm:h-9";
const MAX = 2000;

function fieldError(err: unknown): string {
  return err instanceof ApiError ? (Object.values(err.fields ?? {})[0] ?? errorMessage(err)) : err ? errorMessage(err) : "";
}

/** Close a ticket with its outcome, which the shopper reads in the closing email and on their order. */
function CloseForm({ ticket, onClose, onDone }: { ticket: TicketDetail; onClose: () => void; onDone: (m: string) => void }) {
  const id = useId();
  const [outcome, setOutcome] = useState("");
  const close = useTicketAction("close");
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && !close.isPending && onClose()}
      title={`Close ${ticket.number}`}
      description={`The shopper is emailed the outcome${ticket.order_id ? ", and it shows on their order" : ""}. They can write again if they need more.`}
      submitLabel="Close the ticket"
      savingLabel="Closing"
      pending={close.isPending}
      error={fieldError(close.error)}
      onSubmit={() => close.mutate({ id: ticket.id, text: outcome }, { onSuccess: () => { onClose(); onDone(`${ticket.number} is closed and the shopper is emailed the outcome.`); } })}
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-o`}>Outcome</Label>
        <Textarea id={`${id}-o`} value={outcome} maxLength={500} disabled={close.isPending} onChange={(e) => setOutcome(e.target.value)} aria-describedby={`${id}-on`} />
        <p id={`${id}-on`} className="text-xs text-muted-foreground">For example: a new belt was sent and arrived on 9 Dec 2026. {outcome.length} of 500.</p>
      </div>
    </FormModal>
  );
}

/** Reply to the shopper (emailed and shown on their order) or add a note only the team sees. */
function Answer({ ticket, onDone }: { ticket: TicketDetail; onDone: (m: string) => void }) {
  const id = useId();
  const [text, setText] = useState("");
  const reply = useTicketAction("reply");
  const note = useTicketAction("note");
  const busy = reply.isPending || note.isPending;
  const canReply = useSession().can("support.reply");
  const error = fieldError(reply.error) || fieldError(note.error);
  const send = (which: typeof reply, done: string) =>
    which.mutate({ id: ticket.id, text }, { onSuccess: () => { setText(""); onDone(done); } });
  return (
    <div className="grid gap-2 border-t border-border p-4 sm:p-5">
      <LabelRow htmlFor={id} label="Your words" ai={canReply ? { field: "support.reply", value: text, onChange: setText, disabled: busy, facts: replyFacts(ticket) } : undefined} />
      <Textarea id={id} value={text} maxLength={MAX} rows={4} disabled={busy} onChange={(e) => setText(e.target.value)} aria-describedby={`${id}-n`} />
      <p id={`${id}-n`} className="text-xs text-muted-foreground">
        A reply is emailed to the shopper{ticket.order_id ? " and shows on their order" : ""}. A note stays with the team, for a phone call or an email reply. {text.length} of {MAX}.
      </p>
      {error ? <p role="alert" className="text-sm text-danger">{error}</p> : null}
      <div className="flex flex-wrap gap-2">
        <Button type="button" className={BUTTON} disabled={busy || !text.trim()} onClick={() => send(reply, ticket.order_id ? "Reply sent. The shopper is emailed and sees it on their order." : "Reply sent to their email.")}>
          {reply.isPending ? "Sending" : "Send reply"}
        </Button>
        <Button type="button" variant="outline" className={BUTTON} disabled={busy || !text.trim()} onClick={() => send(note, "Note added. The shopper does not see it.")}>
          {note.isPending ? "Saving" : "Add a note"}
        </Button>
      </div>
    </div>
  );
}

function SheetSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-4 p-4 sm:p-5">
      {["w-40", "w-64", "w-52", "w-72"].map((w) => (
        <Skeleton key={w} className={cn("h-4", w)} />
      ))}
    </div>
  );
}

/**
 * One complaint (S10a1-3): what happened, the month's clock and the day it is due by law, the conversation with the
 * team's notes marked, and Reply, Add a note and Close for support.reply. Everyone else is told who answers.
 */
export function TicketSheet({ id, onClose }: { id: string | null; onClose: () => void }) {
  const { can } = useSession();
  const ticket = useTicket(id);
  const [done, setDone] = useState("");
  const [closing, setClosing] = useState(false);
  const t = ticket.data;
  const allowed = can("support.reply");
  return (
    <>
      <DetailSheet
        open={id !== null}
        onOpenChange={(v) => {
          if (!v) {
            setDone("");
            onClose();
          }
        }}
        title={t ? `${t.number}, ${TOPIC_WORDS[t.topic] ?? t.topic}` : "Complaint"}
        description={t ? `Opened ${formatStamp(t.opened_at)}` : undefined}
        footer={
          t && t.state !== "closed" ? (
            allowed ? (
              <Button type="button" variant="outline" className={BUTTON} onClick={() => setClosing(true)}>
                Close with an outcome
              </Button>
            ) : (
              <p className="text-sm text-muted-foreground">Only owners, admins and operations answer complaints.</p>
            )
          ) : undefined
        }
      >
        {done ? <p role="status" className="border-b border-border bg-surface px-4 py-3 text-sm text-foreground sm:px-5">{done}</p> : null}
        {t ? (
          <>
            <NewsPart row={t.id} part="clock" className="grid gap-2 border-b border-border p-4 sm:p-5">
              <p className="flex flex-wrap items-center gap-2 text-sm">
                <ClockMark ticket={t} />
                <span className="text-foreground">{ticketStateText(t)}</span>
                {t.is_test ? <TestMark /> : null}
              </p>
              {/* A question has no day to settle it by, so its line waits until it says more than the mark above. */}
              {t.order_id || t.clock !== "green" ? (
                <p className="text-sm text-muted-foreground">
                  {clockText(t)}. {t.state === "closed" || !t.order_id ? "" : `To be settled by ${formatDateIst(new Date(t.due_by))}.`}
                </p>
              ) : null}
              <p className="text-sm">
                {t.order_id ? (
                  <>
                    Order{" "}
                    <Link href={`/orders?open=${t.order_id}`} className="underline decoration-current/40 underline-offset-4">
                      {t.order_number}
                    </Link>
                  </>
                ) : (
                  "Asked on the contact page"
                )}
                {t.shopper ? `, ${t.shopper}` : ""}
                {t.email ? <span className="text-muted-foreground">, {t.email}</span> : null}
              </p>
              {t.state === "closed" && t.outcome ? <p className="text-sm text-foreground">Outcome: {t.outcome}</p> : null}
            </NewsPart>
            <NewsPart row={t.id} part="messages">
            <ol aria-label="The conversation" className="grid gap-4 p-4 sm:p-5">
              {t.messages.map((m, i) => (
                <li key={`${m.at}-${i}`} className={cn("grid gap-1", m.author === "note" ? "border-l-2 border-border bg-surface px-3 py-2" : m.author === "team" ? "border-l-2 border-foreground pl-3" : "")}>
                  <p className="text-xs text-muted-foreground">
                    {m.author === "shopper" ? "The shopper" : m.author === "team" ? `Reply by ${m.by || "the team"}` : `Note by ${m.by || "the team"}, only the team sees this`}, {formatStamp(m.at)}
                  </p>
                  <p className="text-sm whitespace-pre-line text-foreground">{m.body}</p>
                </li>
              ))}
            </ol>
            </NewsPart>
            {t.state !== "closed" && allowed ? <Answer ticket={t} onDone={setDone} /> : null}
          </>
        ) : ticket.error ? (
          <p role="alert" className="p-4 text-sm text-danger sm:p-5">{errorMessage(ticket.error)}</p>
        ) : (
          <SheetSkeleton />
        )}
      </DetailSheet>
      {closing && t ? <CloseForm ticket={t} onClose={() => setClosing(false)} onDone={setDone} /> : null}
    </>
  );
}
