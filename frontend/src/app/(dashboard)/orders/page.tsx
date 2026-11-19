import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { OrdersView } from "@/features/orders/components/orders-view";

export const metadata: Metadata = { title: "Orders" };

export default function OrdersPage() {
  return (
    <PermissionGate permission="orders.view">
      <Suspense fallback={<PageHeader title="Orders" />}>
        <OrdersView />
      </Suspense>
    </PermissionGate>
  );
}
