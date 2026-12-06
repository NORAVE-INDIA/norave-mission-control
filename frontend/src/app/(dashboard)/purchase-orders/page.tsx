import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { PurchaseOrdersSkeleton, PurchaseOrdersView } from "@/features/finance/components/purchase-orders-view";

export const metadata: Metadata = { title: "Purchase orders" };

/** Purchase orders (Phase 12a): owners, admins, finance and operations. */
export default function PurchaseOrdersPage() {
  return (
    <PermissionGate permission="purchases.view">
      {/* The view reads the address (the state, the search, the open PO), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Purchase orders" />
            <PurchaseOrdersSkeleton />
          </>
        }
      >
        <PurchaseOrdersView />
      </Suspense>
    </PermissionGate>
  );
}
