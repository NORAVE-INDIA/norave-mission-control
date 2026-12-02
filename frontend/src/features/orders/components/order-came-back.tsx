"use client";

import { RotateCcw } from "lucide-react";
import { useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { PxSelect } from "@/components/shared/px-select";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { formatStamp } from "@/lib/format";

import { type TrackingBody, useOrderAction, useOrderStep } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";
import { CourierFields } from "./order-fulfil";
import { type Done, type Errors, errorsOf, FieldNote } from "./order-parts";
import { type After, RefundAfterDialog } from "./refund-after-dialog";

/** Came back to us (13b-3c): a parcel on its way that returned to us is marked with the reason, then sent out again
 * with a new tracking number (the shopper is emailed it), or refunded (13b-3d). */

const REASONS = [
  { value: "refused", label: "Refused by the shopper" },
  { value: "not_at_home", label: "Nobody at home" },
  { value: "wrong_address", label: "A wrong address" },
  { value: "other", label: "Something else" },
];

function MarkCameBack({
  order,
  onClose,
  onDone,
}: {
  order: OrderDetail;
  onClose: () => void;
  onDone: Done;
}) {
  const id = useId();
  const [reason, setReason] = useState("");
  const [note, setNote] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const mark = useOrderAction<{ reason: string; note: string }>("came-back");
  const submit = () => {
    setErrors({});
    mark.mutate(
      { id: order.id, body: { reason, note } },
      {
        onSuccess: () => {
          onClose();
          onDone("Marked as come back to us. Send it again when it is ready.");
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && onClose()}
      title="Came back to us"
      description="The parcel returned to us. Say why, then send it again or refund it."
      submitLabel="Save"
      pending={mark.isPending}
      error={errors.form}
      onSubmit={submit}
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-r`}>Why it came back</Label>
        <PxSelect
          id={`${id}-r`}
          label="Why it came back"
          value={reason}
          items={REASONS}
          placeholder="Choose a reason"
          onChange={setReason}
          disabled={mark.isPending}
          invalid={!!errors.reason}
          describedBy={`${id}-rn`}
          className="h-11 sm:h-9"
        />
        <FieldNote id={`${id}-rn`} error={errors.reason} />
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-n`}>Note</Label>
        <Input
          id={`${id}-n`}
          value={note}
          maxLength={300}
          disabled={mark.isPending}
          aria-invalid={!!errors.note}
          aria-describedby={`${id}-nn`}
          onChange={(e) => setNote(e.target.value)}
          className="h-11 sm:h-9"
        />
        <FieldNote
          id={`${id}-nn`}
          error={errors.note}
          hint={
            reason === "other"
              ? "Say what happened."
              : "Optional, for the team."
          }
        />
      </div>
    </FormModal>
  );
}

function SendAgain({
  order,
  onClose,
  onDone,
}: {
  order: OrderDetail;
  onClose: () => void;
  onDone: Done;
}) {
  const [courier, setCourier] = useState(order.courier);
  const [tracking, setTracking] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const send = useOrderStep<Omit<TrackingBody, "reason">>("send-again");
  const submit = () => {
    setErrors({});
    send.mutate(
      { id: order.id, body: { courier, tracking, version: order.version } },
      {
        onSuccess: () => {
          onClose();
          onDone("Sent again. The shopper is emailed the new tracking number.");
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && onClose()}
      title="Send again"
      description="Book it with the courier again, then type the new tracking number. The shopper is emailed it."
      submitLabel="Send again"
      pending={send.isPending}
      error={errors.form}
      onSubmit={submit}
    >
      <CourierFields
        courier={courier}
        tracking={tracking}
        onCourier={setCourier}
        onTracking={setTracking}
        errors={errors}
        disabled={send.isPending}
      />
    </FormModal>
  );
}

/** A returned order whose money came in and whose refund has not gone through (13b-3d): its refund is sent again. */
export function refundPending(o: OrderDetail): boolean {
  return (
    o.status === "returned" &&
    o.payments.some((p) => p.status === "captured") &&
    !o.refunds.some((r) => r.status === "processed")
  );
}

/** Under Pack and dispatch for an order on its way: Came back to us, or, once marked, why and when with Send again or
 * Refund; and Lost by the courier, refunded (13b-3d). Everyone who sees the order sees the mark; only owners, admins and
 * operations mark and send again, only owners and admins refund, and the rest are told why. */
export function CameBackPart({
  order,
  allowed,
  canRefund,
  onDone,
}: {
  order: OrderDetail;
  allowed: boolean;
  canRefund: boolean;
  onDone: Done;
}) {
  const [open, setOpen] = useState<"mark" | "send" | After | "retry" | null>(
    null,
  );
  const undo = useOrderStep<Record<string, never>>("came-back/undo");
  const back = order.came_back;
  if (refundPending(order)) {
    return (
      <section className="border-b border-border p-4 sm:p-5">
        <h3 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
          <TitleIcon icon={RotateCcw} />
          Refund not finished
        </h3>
        <p className="mb-3 text-sm text-muted-foreground">
          The order is returned and its credit note issued, but the refund has
          not gone through yet.
        </p>
        {canRefund ? (
          <Button
            type="button"
            variant="outline"
            className="h-11 px-3 sm:h-9"
            onClick={() => setOpen("retry")}
          >
            Send the refund again
          </Button>
        ) : (
          <p className="text-xs text-muted-foreground">
            Only owners and admins refund an order.
          </p>
        )}
        {/* On a retry the server reads from the order whether it came back or was lost; after here is ignored. */}
        {open === "retry" ? (
          <RefundAfterDialog
            order={order}
            after="came_back"
            retry
            onClose={() => setOpen(null)}
            onDone={onDone}
          />
        ) : null}
      </section>
    );
  }
  if (order.status !== "shipped" || (!back && !allowed && !canRefund))
    return null;
  return (
    <section className="border-b border-border p-4 sm:p-5">
      <h3 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={RotateCcw} />
        {back ? "Came back to us" : "If it comes back"}
      </h3>
      <div className="grid gap-3">
        {back ? (
          <div className="grid gap-1 border-l-2 border-danger pl-3">
            <p className="text-sm text-foreground">{back.words}</p>
            {back.note ? (
              <p className="text-sm text-muted-foreground">{back.note}</p>
            ) : null}
            <p className="text-xs text-muted-foreground">
              Marked by {back.by || "the team"} {formatStamp(back.at)}. Send it
              again, or refund it.
            </p>
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">
            Refused, nobody at home or a wrong address: mark it here when the
            courier brings it back.
          </p>
        )}
        {allowed || canRefund ? (
          <div className="flex flex-wrap gap-2">
            {back ? (
              <>
                {allowed ? (
                  <Button
                    type="button"
                    className="h-11 px-4 sm:h-9"
                    onClick={() => setOpen("send")}
                  >
                    Send again
                  </Button>
                ) : null}
                {canRefund ? (
                  <Button
                    type="button"
                    variant="outline"
                    className="h-11 px-4 sm:h-9"
                    onClick={() => setOpen("came_back")}
                  >
                    Refund
                  </Button>
                ) : null}
                {allowed ? (
                  <Button
                    type="button"
                    variant="ghost"
                    className="h-11 px-3 sm:h-9"
                    disabled={undo.isPending}
                    onClick={() =>
                      undo.mutate(
                        { id: order.id, body: {} },
                        {
                          onSuccess: () =>
                            onDone(
                              "Mark taken back. The parcel is on its way as before.",
                            ),
                        },
                      )
                    }
                  >
                    {undo.isPending ? "Saving" : "Take back the mark"}
                  </Button>
                ) : null}
              </>
            ) : (
              <>
                {allowed ? (
                  <Button
                    type="button"
                    variant="outline"
                    className="h-11 px-3 sm:h-9"
                    onClick={() => setOpen("mark")}
                  >
                    Came back to us
                  </Button>
                ) : null}
                {canRefund ? (
                  <Button
                    type="button"
                    variant="ghost"
                    className="h-11 px-3 sm:h-9"
                    onClick={() => setOpen("lost")}
                  >
                    Lost by the courier, refund
                  </Button>
                ) : null}
              </>
            )}
          </div>
        ) : (
          <p className="text-xs text-muted-foreground">
            Only owners, admins and operations send a parcel again, and only
            owners and admins refund it.
          </p>
        )}
        {back && allowed && !canRefund ? (
          <p className="text-xs text-muted-foreground">
            Only owners and admins refund an order.
          </p>
        ) : null}
      </div>
      {open === "mark" ? (
        <MarkCameBack
          order={order}
          onClose={() => setOpen(null)}
          onDone={onDone}
        />
      ) : null}
      {open === "send" ? (
        <SendAgain
          order={order}
          onClose={() => setOpen(null)}
          onDone={onDone}
        />
      ) : null}
      {open === "came_back" || open === "lost" ? (
        <RefundAfterDialog
          order={order}
          after={open}
          retry={false}
          onClose={() => setOpen(null)}
          onDone={onDone}
        />
      ) : null}
    </section>
  );
}
