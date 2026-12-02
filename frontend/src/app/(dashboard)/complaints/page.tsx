import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { ComplaintsView } from "@/features/complaints/components/complaints-view";

export const metadata: Metadata = { title: "Complaints" };

export default function ComplaintsPage() {
  return (
    <PermissionGate permission="support.view">
      <Suspense fallback={<PageHeader title="Complaints" />}>
        <ComplaintsView />
      </Suspense>
    </PermissionGate>
  );
}
