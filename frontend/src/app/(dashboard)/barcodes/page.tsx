import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { BarcodesView } from "@/features/barcodes/components/barcodes-view";

export const metadata: Metadata = { title: "Barcodes" };

export default function BarcodesPage() {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense fallback={<PageHeader title="Barcodes" />}>
        <BarcodesView />
      </Suspense>
    </PermissionGate>
  );
}
