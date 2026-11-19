import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { BagsLeftView } from "@/features/visits/components/bags-left-view";

export const metadata: Metadata = { title: "Bags left behind" };

export default function BagsLeftPage() {
  return (
    <PermissionGate permission="analytics.view">
      <Suspense fallback={<PageHeader title="Bags left behind" />}>
        <BagsLeftView />
      </Suspense>
    </PermissionGate>
  );
}
