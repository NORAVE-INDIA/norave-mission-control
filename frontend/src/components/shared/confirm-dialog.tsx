"use client";

import { FormModal } from "./form-modal";

type ConfirmDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  confirmLabel: string;
  pendingLabel?: string;
  pending?: boolean;
  /** Turns the confirm button off, for example while the details are still loading. */
  submitDisabled?: boolean;
  destructive?: boolean;
  error?: string | null;
  onConfirm: () => void;
  /** Extra content under the description, for example a list of places. */
  children?: React.ReactNode;
};

/** Asks "are you sure" in words. Used instead of the browser's confirm box. */
export function ConfirmDialog({ confirmLabel, pendingLabel = "Working", onConfirm, ...rest }: ConfirmDialogProps) {
  return <FormModal {...rest} submitLabel={confirmLabel} savingLabel={pendingLabel} onSubmit={onConfirm} />;
}
