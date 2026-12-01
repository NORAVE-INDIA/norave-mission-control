import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { GstReturnsView } from "@/features/finance/components/gst-returns-view";

export const metadata: Metadata = { title: "GST returns" };

export default function GstReturnsPage() {
  return (
    <PermissionGate permission="invoices.view">
      <GstReturnsView />
    </PermissionGate>
  );
}
