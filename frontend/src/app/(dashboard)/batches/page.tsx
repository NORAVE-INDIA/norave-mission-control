import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { BatchesView } from "@/features/batches/components/batches-view";

export const metadata: Metadata = { title: "Batches" };

export default function BatchesPage() {
  return (
    <PermissionGate permission="batches.view">
      <BatchesView />
    </PermissionGate>
  );
}
