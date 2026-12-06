import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { ToolsView } from "@/features/tools/components/tools-view";

export const metadata: Metadata = { title: "Tools" };

export default function ToolsPage() {
  return (
    <PermissionGate permission="catalog.view">
      <ToolsView />
    </PermissionGate>
  );
}
