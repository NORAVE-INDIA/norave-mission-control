import type { Metadata } from "next";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { SystemOverview } from "@/features/system/components/system-overview";
import { MarkAllSeen } from "@/features/news/components/news-bits";

export const metadata: Metadata = { title: "System" };

export default function SystemPage() {
  return (
    <PermissionGate permission="system.view">
      <PageHeader title="System" description="How the server, the outside services, the publishing queue and the jobs are doing." action={<MarkAllSeen tab="/system" />} />
      <SystemOverview full />
    </PermissionGate>
  );
}
