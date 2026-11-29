"use client";

import { StickyNote } from "lucide-react";
import { useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { useOrderAction } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";

/** Hold an order and the team's own notes on it (S10a1-2, step 13b-2a). Neither ever reaches the shopper. */

type Done = (message: string) => void;
type Errors = Record<string, string>;

const BUTTON = "h-11 px-4 sm:h-9";

function errorsOf(err: unknown): Errors {
  return err instanceof ApiError && err.fields ? err.fields : { form: errorMessage(err) };
}

function HoldForm({ order, onClose, onDone }: { order: OrderDetail; onClose: () => void; onDone: Done }) {
  const id = useId();
  const [reason, setReason] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const hold = useOrderAction<{ reason: string }>("hold");
  const submit = () => {
    setErrors({});
    hold.mutate(
      { id: order.id, body: { reason } },
      {
        onSuccess: () => {
          onClose();
          onDone("On hold. It cannot be packed or dispatched until the hold is released.");
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal open onOpenChange={(v) => !v && onClose()} title="Hold this order" description="A held order cannot be packed or dispatched. The shopper is not told." submitLabel="Hold" pending={hold.isPending} error={errors.form} onSubmit={submit}>
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-r`}>Why</Label>
        <Input id={`${id}-r`} value={reason} maxLength={300} disabled={hold.isPending} aria-invalid={!!errors.reason} aria-describedby={`${id}-rn`} onChange={(e) => setReason(e.target.value)} className="h-11 sm:h-9" />
        <p id={`${id}-rn`} className={errors.reason ? "text-xs text-danger" : "text-xs text-muted-foreground"}>{errors.reason || "For example: the pincode does not match the city."}</p>
      </div>
    </FormModal>
  );
}

/** At the top of Pack and dispatch: why the order is held with Release, or Hold for an order not held yet. */
export function HoldBar({ order, allowed, onDone }: { order: OrderDetail; allowed: boolean; onDone: Done }) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const release = useOrderAction<Record<string, never>>("release");
  const free = () => {
    setError("");
    release.mutate({ id: order.id, body: {} }, { onSuccess: () => onDone("Hold released. It can be packed and dispatched again."), onError: (e) => setError(errorMessage(e)) });
  };
  if (order.hold) {
    return (
      <div role="status" className="grid gap-2 border border-danger/40 p-3">
        <p className="text-sm text-danger">On hold: {order.hold.reason}</p>
        <p className="text-xs text-muted-foreground">
          By {order.hold.by}, {formatStamp(order.hold.at)}. It cannot be packed or dispatched until the hold is released.
        </p>
        {error ? <p role="alert" className="text-sm text-danger">{error}</p> : null}
        {allowed ? (
          <Button type="button" variant="outline" className={`${BUTTON} justify-self-start`} disabled={release.isPending} onClick={free}>
            {release.isPending ? "Saving" : "Release the hold"}
          </Button>
        ) : null}
      </div>
    );
  }
  if (!allowed) return null;
  return (
    <>
      <Button type="button" variant="ghost" className={`${BUTTON} justify-self-start`} onClick={() => setOpen(true)}>
        Hold this order
      </Button>
      {open ? <HoldForm order={order} onClose={() => setOpen(false)} onDone={onDone} /> : null}
    </>
  );
}

/** Team notes, oldest first, with a box to add one. Shown only to people who see contact details. */
export function NotesPart({ order, onDone }: { order: OrderDetail; onDone: Done }) {
  const id = useId();
  const { can } = useSession();
  const [body, setBody] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const add = useOrderAction<{ body: string }>("notes");
  if (!can("orders.view_contact")) return null;
  const allowed = can("orders.fulfil");
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setErrors({});
    add.mutate(
      { id: order.id, body: { body } },
      {
        onSuccess: () => {
          setBody("");
          onDone("Note added.");
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <section className="border-b border-border p-4 sm:p-5">
      <h3 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={StickyNote} />
        Team notes
      </h3>
      <div className="grid gap-3">
        <p className="text-sm text-muted-foreground">Only the team sees these. The shopper never does.</p>
        {order.notes.length > 0 ? (
          <ul className="grid">
            {order.notes.map((n, i) => (
              <li key={`${n.at}-${i}`} className="grid gap-0.5 border-b border-border py-2.5 last:border-b-0">
                <p className="text-sm whitespace-pre-line text-foreground">{n.body}</p>
                <p className="text-xs text-muted-foreground">
                  {n.by}, {formatStamp(n.at)}
                </p>
              </li>
            ))}
          </ul>
        ) : null}
        {allowed ? (
          <form onSubmit={submit} className="grid gap-2">
            <Label htmlFor={`${id}-n`} className="sr-only">
              New note
            </Label>
            <Textarea id={`${id}-n`} value={body} maxLength={1000} rows={2} placeholder="Add a note for the team" disabled={add.isPending} aria-invalid={!!errors.body || !!errors.form} aria-describedby={`${id}-nn`} onChange={(e) => setBody(e.target.value)} />
            {errors.body || errors.form ? (
              <p id={`${id}-nn`} role="alert" className="text-xs text-danger">
                {errors.body || errors.form}
              </p>
            ) : null}
            <Button type="submit" className={`${BUTTON} justify-self-start`} disabled={add.isPending || !body.trim()}>
              {add.isPending ? "Saving" : "Add note"}
            </Button>
          </form>
        ) : (
          <p className="text-sm text-muted-foreground">Only owners, admins and operations write notes.</p>
        )}
      </div>
    </section>
  );
}
