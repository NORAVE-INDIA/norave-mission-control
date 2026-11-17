import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { BatchDetailView } from "@/features/batches/components/batch-detail-view";

export const metadata: Metadata = { title: "Batch" };

export default async function BatchPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return (
    <PermissionGate permission="batches.view">
      <BatchDetailView id={id} />
    </PermissionGate>
  );
}
