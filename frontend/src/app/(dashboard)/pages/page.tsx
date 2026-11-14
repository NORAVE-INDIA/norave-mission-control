import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { PagesView } from "@/features/pages/components/pages-view";

export const metadata: Metadata = { title: "Pages" };

export default function PagesPage() {
  return (
    <PermissionGate permission="content.view">
      <PagesView />
    </PermissionGate>
  );
}
