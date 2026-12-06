import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { PnlSkeleton, PnlView } from "@/features/finance/components/pnl-view";

export const metadata: Metadata = { title: "Profit and loss" };

/** Profit and loss (Phase 13c): owners, admins and finance (money and costs rights; the server checks both). */
export default function ProfitPage() {
  return (
    <PermissionGate permission="costs.view">
      {/* The view reads the address (the month), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Profit and loss" />
            <PnlSkeleton />
          </>
        }
      >
        <PnlView />
      </Suspense>
    </PermissionGate>
  );
}
