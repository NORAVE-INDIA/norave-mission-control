import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { LiveView } from "@/features/visits/components/live-view";

export const metadata: Metadata = { title: "Live" };

export default function LivePage() {
  return (
    <PermissionGate permission="analytics.view">
      <Suspense fallback={<PageHeader title="Live" />}>
        <LiveView />
      </Suspense>
    </PermissionGate>
  );
}
