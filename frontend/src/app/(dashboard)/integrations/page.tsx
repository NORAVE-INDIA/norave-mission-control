import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { IntegrationsView } from "@/features/integrations/components/integrations-view";

export const metadata: Metadata = { title: "Integrations" };

export default function IntegrationsPage() {
  return (
    <PermissionGate permission="integrations.view">
      <IntegrationsView />
    </PermissionGate>
  );
}
