import type { Metadata } from "next";
import { Suspense } from "react";
import { History } from "lucide-react";

import { PermissionGate } from "@/components/shared/permission-gate";
import { Panel } from "@/components/shared/panel";
import { PageHeader } from "@/components/shared/page-header";
import { AuditListSkeleton } from "@/features/audit/components/audit-row";
import { AuditView } from "@/features/audit/components/audit-view";

export const metadata: Metadata = { title: "Audit log" };

export default function AuditPage() {
  return (
    <PermissionGate permission="audit.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Audit log" />
            <Panel title="Activity" icon={History} className="[&>div]:p-0">
              <AuditListSkeleton />
            </Panel>
          </>
        }
      >
        <AuditView />
      </Suspense>
    </PermissionGate>
  );
}
