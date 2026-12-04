import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { SizeChartsView } from "@/features/catalog/components/size-charts-view";

export const metadata: Metadata = { title: "Size charts" };

export default function SizeChartsPage() {
  return (
    <PermissionGate permission="catalog.view">
      <SizeChartsView />
    </PermissionGate>
  );
}
