"use client";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { errorMessage } from "@/lib/api/client";

import { useSendPasswordReset } from "../api/hooks";
import type { Member } from "../api/schemas";

type Props = { member: Member; onClose: () => void; onSent: (message: string) => void };

/** Confirms emailing a member a password reset link. The link goes only to their inbox; the API asks for a fresh 2FA code. */
export function ResetPasswordDialog({ member, onClose, onSent }: Props) {
  const send = useSendPasswordReset();
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => !open && onClose()}
      title={`Send ${member.full_name} a password reset?`}
      description={`A link to choose a new password goes to ${member.email}. It works once, for 30 minutes. Their current password keeps working until they use it, then they are signed out everywhere.`}
      confirmLabel="Send link"
      pendingLabel="Sending"
      pending={send.isPending}
      error={send.isError ? errorMessage(send.error) : null}
      onConfirm={() =>
        send.mutate(member.id, {
          onSuccess: () => {
            onSent(`A password reset link is on its way to ${member.full_name}.`);
            onClose();
          },
        })
      }
    />
  );
}
