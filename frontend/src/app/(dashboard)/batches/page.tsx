import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { BatchesView } from "@/features/batches/components/batches-view";

export const metadata: Metadata = { title: "Batches" };

export default function BatchesPage() {
  return (
    <PermissionGate permission="batches.view">
      <Suspense fallback={<PageHeader title="Batches" />}>
        <BatchesView />
      </Suspense>
    </PermissionGate>
  );
}
