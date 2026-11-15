"use client";

import { useId, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PasswordInput } from "@/components/shared/password-input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useDeleteMember } from "../api/hooks";
import type { Member } from "../api/schemas";

type Props = { member: Member | null; onClose: () => void; onChanged: (message: string) => void };

/**
 * Deletes a disabled member for good, after the owner types their own password. The API then asks for a fresh 2FA
 * code too, like every team change.
 */
export function DeleteMemberDialog({ member, onClose, onChanged }: Props) {
  const remove = useDeleteMember();
  const [password, setPassword] = useState("");
  const id = useId();
  if (!member) return null;
  const wrong = remove.error instanceof ApiError && remove.error.code === "WRONG_PASSWORD";
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => !open && onClose()}
      title={`Delete ${member.full_name} for good?`}
      description="Their account, email, password, authenticator and profile photo are removed and cannot be brought back. The activity log keeps what they did under their name. Their email can be invited again as a new person."
      confirmLabel="Delete for good"
      pendingLabel="Deleting"
      destructive
      submitDisabled={password.length === 0}
      pending={remove.isPending}
      error={remove.isError && !wrong ? errorMessage(remove.error) : null}
      onConfirm={() =>
        remove.mutate(
          { id: member.id, password },
          {
            onSuccess: () => {
              onChanged(`${member.full_name} is deleted.`);
              onClose();
            },
          },
        )
      }
    >
      <FormField id={id} label="Your password" error={wrong ? "That password is not right." : undefined}>
        <PasswordInput
          {...fieldProps(id, wrong ? "That password is not right." : undefined)}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoComplete="current-password"
          disabled={remove.isPending}
          className="h-11 text-base"
          autoFocus
        />
      </FormField>
    </ConfirmDialog>
  );
}
