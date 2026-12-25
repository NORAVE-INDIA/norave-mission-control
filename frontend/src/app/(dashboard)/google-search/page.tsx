import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { GoogleSearchView } from "@/features/visits/components/google-search-view";

export const metadata: Metadata = { title: "Google search" };

export default function GoogleSearchPage() {
  return (
    <PermissionGate permission="analytics.view">
      <Suspense fallback={<PageHeader title="Google search" />}>
        <GoogleSearchView />
      </Suspense>
    </PermissionGate>
  );
}
