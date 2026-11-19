"use client";

import { useId, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PasswordInput } from "@/components/shared/password-input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useSetMemberPassword } from "../api/hooks";
import type { Member } from "../api/schemas";

type Props = { member: Member; onClose: () => void; onChanged: (message: string) => void };

/** An owner or admin types a member's new password. The API asks for a fresh 2FA code, then signs the member out everywhere. */
export function SetPasswordDialog({ member, onClose, onChanged }: Props) {
  const set = useSetMemberPassword();
  const [password, setPassword] = useState("");
  const id = useId();
  const fieldError = set.error instanceof ApiError && set.error.code === "VALIDATION" ? errorMessage(set.error) : undefined;
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => !open && onClose()}
      title={`Set a new password for ${member.full_name}?`}
      description={`They are signed out everywhere and sign in again with this password${member.two_factor ? " and their authenticator" : ""}. Tell it to them yourself, it is not emailed.`}
      confirmLabel="Set password"
      pendingLabel="Saving"
      submitDisabled={password.length === 0}
      pending={set.isPending}
      error={set.isError && !fieldError ? errorMessage(set.error) : null}
      onConfirm={() =>
        set.mutate(
          { id: member.id, password },
          {
            onSuccess: () => {
              onChanged(`${member.full_name} has a new password and is signed out everywhere.`);
              onClose();
            },
          },
        )
      }
    >
      <FormField id={id} label="New password" error={fieldError}>
        <PasswordInput
          {...fieldProps(id, fieldError)}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoComplete="new-password"
          disabled={set.isPending}
          className="h-11 text-base"
          autoFocus
        />
      </FormField>
    </ConfirmDialog>
  );
}
