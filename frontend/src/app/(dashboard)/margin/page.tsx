import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { MarginSkeleton, MarginView } from "@/features/finance/components/margin-view";

export const metadata: Metadata = { title: "Margin" };

/** Margin (Phase 13b): owners, admins and finance (money and costs rights; the server checks both). */
export default function MarginPage() {
  return (
    <PermissionGate permission="costs.view">
      {/* The view reads the address (the range, the view), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Margin" />
            <MarginSkeleton />
          </>
        }
      >
        <MarginView />
      </Suspense>
    </PermissionGate>
  );
}
