import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { BotsView } from "@/features/ai/components/bots-view";

export const metadata: Metadata = { title: "AI bots" };

export default function AIBotsPage() {
  return (
    <PermissionGate permission="catalog.view">
      <BotsView />
    </PermissionGate>
  );
}
