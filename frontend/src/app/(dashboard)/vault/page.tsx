import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { VaultView } from "@/features/vault/components/vault-view";

export const metadata: Metadata = { title: "Vault" };

export default function VaultPage() {
  return (
    <PermissionGate permission="vault.view">
      <VaultView />
    </PermissionGate>
  );
}
