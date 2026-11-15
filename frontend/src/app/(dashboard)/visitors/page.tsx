import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { VisitorsView } from "@/features/visits/components/visitors-view";

export const metadata: Metadata = { title: "Visitors" };

export default function VisitorsPage() {
  return (
    <PermissionGate permission="dashboard.view">
      <Suspense fallback={<PageHeader title="Visitors" />}>
        <VisitorsView />
      </Suspense>
    </PermissionGate>
  );
}
