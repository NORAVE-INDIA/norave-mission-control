import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { PartnersView } from "@/features/finance/components/partners-view";

export const metadata: Metadata = { title: "Partners" };

export default function PartnersPage() {
  return (
    <PermissionGate permission="expenses.view">
      <PartnersView />
    </PermissionGate>
  );
}
