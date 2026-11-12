"use client";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { errorMessage } from "@/lib/api/client";

import { useUpdateMember } from "../api/hooks";
import type { Member } from "../api/schemas";

type Props = { member: Member | null; enable: boolean; onClose: () => void; onChanged: (message: string) => void };

/** Confirms disabling or enabling a member. The API then asks for a fresh 2FA code. */
export function ToggleMemberDialog({ member, enable, onClose, onChanged }: Props) {
  const update = useUpdateMember();
  if (!member) return null;
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => !open && onClose()}
      title={enable ? `Enable ${member.full_name}?` : `Disable ${member.full_name}?`}
      description={
        enable
          ? "They will be able to sign in again with their password and authenticator."
          : "They are signed out everywhere and cannot sign in until you enable them again. Nothing they did is removed."
      }
      confirmLabel={enable ? "Enable" : "Disable"}
      pendingLabel="Saving"
      destructive={!enable}
      pending={update.isPending}
      error={update.isError ? errorMessage(update.error) : null}
      onConfirm={() =>
        update.mutate(
          { id: member.id, status: enable ? "active" : "disabled" },
          {
            onSuccess: () => {
              onChanged(enable ? `${member.full_name} can sign in again.` : `${member.full_name} is disabled.`);
              onClose();
            },
          },
        )
      }
    />
  );
}
