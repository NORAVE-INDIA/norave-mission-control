"use client";

import { useId, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";

import { useRefundAfterLeft } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";

const MAX = 250;

export type After = "came_back" | "lost";

type Props = {
  order: OrderDetail;
  after: After;
  retry: boolean;
  onClose: () => void;
  onDone: (message: string) => void;
};

/** An owner or admin refunds in full an order that left us (13b-3d): it came back to us, or the courier lost it. The
 * reason is printed on the credit note. The API asks for a fresh code or password; asking twice never refunds twice. */
export function RefundAfterDialog({
  order,
  after,
  retry,
  onClose,
  onDone,
}: Props) {
  const refund = useRefundAfterLeft();
  const [reason, setReason] = useState(
    retry
      ? "Sending the refund again"
      : after === "came_back"
        ? (order.came_back?.words ?? "")
        : "",
  );
  const id = useId();
  const fieldError =
    refund.error instanceof ApiError && refund.error.code === "VALIDATION"
      ? errorMessage(refund.error)
      : undefined;
  const total = formatPaise(order.total_paise);
  const lost = after === "lost";
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => !open && !refund.isPending && onClose()}
      title={
        retry
          ? `Send the refund for ${order.number} again?`
          : lost
            ? `Refund ${order.number}, lost by the courier?`
            : `Refund ${order.number}, which came back to us?`
      }
      description={
        retry
          ? `The order is returned but its refund has not gone through. This asks the payment engine again for ${total}, and it is never refunded twice.`
          : lost
            ? `${total} goes back to the shopper in full, its invoice is reduced by a credit note and the shopper is emailed. Nothing goes back to stock, so claim the parcel from the courier. This cannot be undone.`
            : `${total} goes back to the shopper in full, the pieces go back to stock, its invoice is reduced by a credit note and the shopper is emailed. This cannot be undone.`
      }
      confirmLabel={retry ? "Send the refund again" : `Refund ${total}`}
      pendingLabel="Refunding"
      destructive
      submitDisabled={reason.trim().length < 3 || reason.length > MAX}
      pending={refund.isPending}
      error={refund.isError && !fieldError ? errorMessage(refund.error) : null}
      onConfirm={() =>
        refund.mutate(
          { id: order.id, after, reason },
          {
            onSuccess: (out) => {
              onDone(
                out.refund_status === "processed"
                  ? `${order.number} is refunded, ${total}.`
                  : `The refund of ${total} for ${order.number} is on its way.`,
              );
              onClose();
            },
          },
        )
      }
    >
      <FormField
        id={id}
        label="Reason"
        error={fieldError}
        hint="Printed on the credit note, and shown on the order's timeline and in the audit log."
      >
        <Textarea
          {...fieldProps(id, fieldError, true)}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          maxLength={MAX}
          disabled={refund.isPending}
          placeholder={
            lost
              ? "For example, no courier scan for three weeks"
              : "For example, refused by the shopper"
          }
          className="min-h-24 text-base"
          autoFocus
        />
      </FormField>
      <LetterCount n={reason.length} max={MAX} />
    </ConfirmDialog>
  );
}
