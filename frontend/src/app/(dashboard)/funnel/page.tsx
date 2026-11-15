import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { FunnelView } from "@/features/visits/components/funnel-view";

export const metadata: Metadata = { title: "Funnel" };

export default function FunnelPage() {
  return (
    <PermissionGate permission="dashboard.view">
      <Suspense fallback={<PageHeader title="Funnel" />}>
        <FunnelView />
      </Suspense>
    </PermissionGate>
  );
}
