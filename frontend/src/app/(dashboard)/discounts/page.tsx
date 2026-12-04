import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { DiscountsView } from "@/features/catalog/components/discounts-view";

export const metadata: Metadata = { title: "Discounts" };

export default function DiscountsPage() {
  return (
    <PermissionGate permission="catalog.view">
      <DiscountsView />
    </PermissionGate>
  );
}
