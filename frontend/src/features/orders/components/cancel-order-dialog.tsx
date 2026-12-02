"use client";

import { useId, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";

import { useCancelOrder } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";

const MAX = 300;

type Props = { order: OrderDetail; retry: boolean; onClose: () => void; onDone: (message: string) => void };

/** An owner or admin cancels a paid order and refunds it in full, with a reason for the timeline. The API asks for a
 * fresh code or password; asking twice never refunds twice, so a retry after a failed refund is safe. */
export function CancelOrderDialog({ order, retry, onClose, onDone }: Props) {
  const cancel = useCancelOrder();
  // A retry starts from the reason given when it was cancelled, still editable (an order cancelled another way may have none).
  // Accepting a shopper's request to cancel (S10a1-2) starts from their own reason, still editable.
  const asked = order.cancel_requests.find((r) => r.state === "open");
  const [reason, setReason] = useState(
    retry ? order.cancel_reason.slice(0, MAX) : asked ? `The shopper asked to cancel${asked.reason ? `: ${asked.reason}` : ""}`.slice(0, MAX) : "",
  );
  const id = useId();
  const fieldError = cancel.error instanceof ApiError && cancel.error.code === "VALIDATION" ? errorMessage(cancel.error) : undefined;
  const total = formatPaise(order.total_paise);
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => !open && !cancel.isPending && onClose()}
      title={retry ? `Send the refund for ${order.number} again?` : `Cancel ${order.number} and refund ${total}?`}
      description={
        retry
          ? `The order is cancelled but its refund has not gone through. This asks the payment engine again for ${total}, and it is never refunded twice.`
          : `${total} goes back to the shopper in full, the pieces go back to their batch or to stock, and the shopper is emailed. This cannot be undone.`
      }
      confirmLabel={retry ? "Send the refund again" : `Cancel and refund ${total}`}
      pendingLabel="Refunding"
      destructive
      submitDisabled={reason.trim().length === 0 || reason.length > MAX}
      pending={cancel.isPending}
      error={cancel.isError && !fieldError ? errorMessage(cancel.error) : null}
      onConfirm={() =>
        cancel.mutate(
          { id: order.id, reason },
          {
            onSuccess: (out) => {
              onDone(out.refund_status === "processed" ? `${order.number} is cancelled and ${total} is refunded.` : `${order.number} is cancelled. The refund of ${total} is on its way.`);
              onClose();
            },
          },
        )
      }
    >
      <FormField id={id} label="Reason" error={fieldError} hint="Shown on the order's timeline and in the audit log.">
        <Textarea
          {...fieldProps(id, fieldError, true)}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          maxLength={MAX}
          disabled={cancel.isPending}
          placeholder="For example, the shopper asked to cancel"
          className="min-h-24 text-base"
          autoFocus
        />
      </FormField>
      <LetterCount n={reason.length} max={MAX} />
    </ConfirmDialog>
  );
}
