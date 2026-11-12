import type { Metadata } from "next";
import { Suspense } from "react";

import { EntityTableSkeleton } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { LeadsView } from "@/features/leads/components/leads-view";

export const metadata: Metadata = { title: "Leads" };

export default function LeadsPage() {
  return (
    <PermissionGate permission="leads.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Leads" />
            <div className="border border-border">
              <EntityTableSkeleton columns={5} />
            </div>
          </>
        }
      >
        <LeadsView />
      </Suspense>
    </PermissionGate>
  );
}
