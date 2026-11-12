"use client";

import { useId, useState } from "react";

import { FormField } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { ROLE_LABEL, type Role } from "@/features/auth/api/schemas";
import { errorMessage } from "@/lib/api/client";

import { useUpdateMember } from "../api/hooks";
import type { Member } from "../api/schemas";
import { RoleSelect, rolesFor } from "./role-select";

type Props = { member: Member | null; actorRole: Role; onClose: () => void; onChanged: (message: string) => void };

/** Mount with a `key` of the member's id so it starts from their current role. */
export function ChangeRoleDialog({ member, actorRole, onClose, onChanged }: Props) {
  const update = useUpdateMember();
  const id = useId();
  const [role, setRole] = useState<Role>(member?.role ?? "viewer");
  if (!member) return null;

  return (
    <FormModal
      open
      onOpenChange={(open) => !open && onClose()}
      title={`Change ${member.full_name}'s role`}
      description="They are signed out everywhere and sign in again with the new role. You will be asked for a fresh code."
      submitLabel="Change role"
      savingLabel="Saving"
      pending={update.isPending}
      submitDisabled={role === member.role}
      error={update.isError ? errorMessage(update.error) : null}
      onSubmit={() =>
        update.mutate(
          { id: member.id, role },
          {
            onSuccess: () => {
              onChanged(`${member.full_name} is now ${ROLE_LABEL[role]}.`);
              onClose();
            },
          },
        )
      }
    >
      <FormField id={id} label="Role">
        <RoleSelect id={id} value={role} onChange={setRole} allowed={rolesFor(actorRole)} disabled={update.isPending} />
      </FormField>
    </FormModal>
  );
}
