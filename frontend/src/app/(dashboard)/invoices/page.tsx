import type { Metadata } from "next";
import { Suspense } from "react";

import { EntityTableSkeleton } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { InvoicesView } from "@/features/finance/components/invoices-view";

export const metadata: Metadata = { title: "Invoices" };

export default function InvoicesPage() {
  return (
    <PermissionGate permission="invoices.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Invoices" />
            <div className="border border-border">
              <EntityTableSkeleton columns={5} />
            </div>
          </>
        }
      >
        <InvoicesView />
      </Suspense>
    </PermissionGate>
  );
}
