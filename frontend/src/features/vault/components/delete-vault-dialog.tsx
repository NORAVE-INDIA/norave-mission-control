"use client";

import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { errorMessage } from "@/lib/api/client";

import { useDeleteVaultItem } from "../api/hooks";
import type { VaultItem } from "../api/schemas";

type Props = { item: Pick<VaultItem, "id" | "name">; onClose: () => void; onDeleted: (message: string) => void };

/** Asks before removing an item. The API asks for a fresh 2FA code when it is confirmed. */
export function DeleteVaultDialog({ item, onClose, onDeleted }: Props) {
  const del = useDeleteVaultItem();
  const [problem, setProblem] = useState<string | null>(null);
  return (
    <ConfirmDialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={`Delete ${item.name}?`}
      description="The saved value is removed from the Vault. Anything that still uses it will stop working."
      confirmLabel="Delete"
      pendingLabel="Deleting"
      destructive
      pending={del.isPending}
      error={problem}
      onConfirm={() => {
        setProblem(null);
        del.mutate(item.id, {
          onSuccess: () => {
            onDeleted(`${item.name} is deleted.`);
            onClose();
          },
          onError: (e) => setProblem(errorMessage(e)),
        });
      }}
    />
  );
}
