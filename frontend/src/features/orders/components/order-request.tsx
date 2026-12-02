"use client";

import { LifeBuoy, Undo2 } from "lucide-react";
import Link from "next/link";
import { useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { TOPIC_WORDS } from "@/features/complaints/api/schemas";
import { useSession } from "@/features/auth/components/session-provider";
import { NewsPart } from "@/features/news/components/news-bits";
import { formatStamp } from "@/lib/format";

import { useOrderAction } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";
import { type Done, type Errors, errorsOf } from "./order-parts";

/** Requests to cancel (S10a1-2): what the shopper asked, and how the team settles it. */

const BUTTON = "h-11 px-4 sm:h-9";
type Request = OrderDetail["cancel_requests"][number];

/** How a settled request ended, in a line. */
export function settledText(r: Request): string {
  const when = r.decided_at ? ` ${formatStamp(r.decided_at)}` : "";
  if (r.state === "accepted") return `Accepted by ${r.decided_by || "the team"}${when}, refunded in full.`;
  return `Kept: the order went ahead${r.decided_by ? `, marked by ${r.decided_by}` : ""}${when}.`;
}

function KeepForm({ order, onClose, onDone }: { order: OrderDetail; onClose: () => void; onDone: Done }) {
  const id = useId();
  const [note, setNote] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const keep = useOrderAction<{ note: string }>("keep");
  const submit = () => {
    setErrors({});
    keep.mutate(
      { id: order.id, body: { note } },
      {
        onSuccess: () => {
          onClose();
          onDone("The order goes ahead. The shopper is emailed that it is no longer being cancelled.");
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && onClose()}
      title="The shopper kept the order"
      description="Use this after speaking with the shopper. The request closes, the order can be packed again and the shopper is emailed that it goes ahead."
      submitLabel="Keep the order"
      savingLabel="Saving"
      pending={keep.isPending}
      error={errors.form}
      onSubmit={submit}
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-n`}>What was agreed (optional)</Label>
        <Textarea id={`${id}-n`} value={note} maxLength={300} disabled={keep.isPending} aria-invalid={!!errors.note} aria-describedby={`${id}-nn`} onChange={(e) => setNote(e.target.value)} />
        <p id={`${id}-nn`} className={errors.note ? "text-xs text-danger" : "text-xs text-muted-foreground"}>
          {errors.note || "For example: called, they will keep the size. Only the team sees this."}
        </p>
      </div>
    </FormModal>
  );
}

/**
 * The shopper's requests to cancel on an order. An open one leads with when they asked, why, and when the store
 * accepts it by itself; owners and admins accept it (Cancel and refund, onAccept) or mark that the shopper kept the
 * order. Everyone else is told who may. Settled requests follow as a short history.
 */
export function RequestPart({ order, onAccept, onDone }: { order: OrderDetail; onAccept: () => void; onDone: Done }) {
  const { can } = useSession();
  const [keeping, setKeeping] = useState(false);
  if (order.cancel_requests.length === 0) return null;
  const open = order.cancel_requests.find((r) => r.state === "open");
  const past = order.cancel_requests.filter((r) => r.state !== "open");
  return (
    <NewsPart row={order.id} part="cancel-request">
    <section aria-label="Requests to cancel" className="border-b border-border p-4 sm:p-5">
      <h3 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={Undo2} />
        {open ? "The shopper asked to cancel" : "Requests to cancel"}
      </h3>
      {open ? (
        <div className="grid gap-3 border-l-2 border-danger pl-3">
          <p className="text-sm text-foreground">
            Asked {formatStamp(open.requested_at)}
            {open.reason ? `: ${open.reason}.` : ", no reason given."}
          </p>
          <p className="text-sm text-muted-foreground">
            It cannot be {order.status === "packed" ? "dispatched" : "packed"} until this is settled.{" "}
            {open.accept_by ? `If nobody acts, it is cancelled and refunded in full ${formatStamp(open.accept_by)}.` : ""}
          </p>
          {can("orders.refund") ? (
            <div className="flex flex-wrap gap-2">
              <Button type="button" variant="outline" className={`${BUTTON} text-danger`} onClick={onAccept}>
                Accept and refund
              </Button>
              <Button type="button" variant="outline" className={BUTTON} onClick={() => setKeeping(true)}>
                The shopper kept the order
              </Button>
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">Only owners and admins accept a request to cancel or mark that the shopper kept the order.</p>
          )}
        </div>
      ) : null}
      {past.length > 0 ? (
        <ul aria-label="Earlier requests to cancel" className={open ? "mt-4 grid gap-2" : "grid gap-2"}>
          {past.map((r) => (
            <li key={r.requested_at} className="text-sm">
              <p className="text-foreground">
                Asked {formatStamp(r.requested_at)}
                {r.reason ? `: ${r.reason}` : ""}
              </p>
              <p className="text-muted-foreground">{settledText(r)}</p>
              {r.note ? <p className="text-muted-foreground">Note: {r.note}</p> : null}
            </li>
          ))}
        </ul>
      ) : null}
      {keeping ? <KeepForm order={order} onClose={() => setKeeping(false)} onDone={onDone} /> : null}
    </section>
    </NewsPart>
  );
}

/** Help with this order on this order (S10a1-3): each ticket and how it stands, opening it in Complaints for the people
 * who answer them. */
export function TicketsPart({ order }: { order: OrderDetail }) {
  const { can } = useSession();
  if (order.tickets.length === 0) return null;
  return (
    <section aria-label="Help asked on this order" className="border-b border-border p-4 sm:p-5">
      <h3 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={LifeBuoy} />
        Help asked
      </h3>
      <ul className="grid gap-2">
        {order.tickets.map((t) => (
          <li key={t.id} className="flex flex-wrap items-baseline justify-between gap-x-4 text-sm">
            {can("support.view") ? (
              <Link href={`/complaints?open=${t.id}`} className="underline decoration-current/40 underline-offset-4">
                {t.number}, {TOPIC_WORDS[t.topic] ?? t.topic}
              </Link>
            ) : (
              <span>
                {t.number}, {TOPIC_WORDS[t.topic] ?? t.topic}
              </span>
            )}
            <span className="text-muted-foreground">
              {t.state === "closed" ? "Closed" : t.state === "answered" ? "Answered" : "Waiting for us"}, opened {formatStamp(t.opened_at)}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
