import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { DeliveryView } from "@/features/delivery/components/delivery-view";

export const metadata: Metadata = { title: "Delivery" };

export default function DeliveryPage() {
  return (
    <PermissionGate permission="orders.view">
      <DeliveryView />
    </PermissionGate>
  );
}
