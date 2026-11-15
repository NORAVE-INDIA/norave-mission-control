import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { DemandView } from "@/features/visits/components/demand-view";

export const metadata: Metadata = { title: "Demand" };

export default function DemandPage() {
  return (
    <PermissionGate permission="analytics.view">
      <Suspense fallback={<PageHeader title="Demand" />}>
        <DemandView />
      </Suspense>
    </PermissionGate>
  );
}
