import type { Metadata } from "next";
import { Suspense } from "react";

import { EntityTableSkeleton } from "@/components/shared/entity-table";
import { KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { AmazonView } from "@/features/amazon/components/amazon-view";

export const metadata: Metadata = { title: "Amazon" };

export default function AmazonPage() {
  return (
    <PermissionGate permission="amazon.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Amazon" />
            <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
              {[0, 1, 2, 3].map((i) => (
                <KpiTileSkeleton key={i} />
              ))}
            </div>
            <div className="border border-border">
              <EntityTableSkeleton columns={4} />
            </div>
          </>
        }
      >
        <AmazonView />
      </Suspense>
    </PermissionGate>
  );
}
