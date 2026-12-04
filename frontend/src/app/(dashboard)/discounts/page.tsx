import type { Metadata } from "next";
import { Suspense } from "react";

import { EntityTableSkeleton } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { DiscountsView } from "@/features/catalog/components/discounts-view";

export const metadata: Metadata = { title: "Discounts" };

export default function DiscountsPage() {
  return (
    <PermissionGate permission="catalog.view">
      {/* The view reads the address (which code is open, codes or creators), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Discounts" />
            <div className="border border-border">
              <EntityTableSkeleton columns={7} />
            </div>
          </>
        }
      >
        <DiscountsView />
      </Suspense>
    </PermissionGate>
  );
}
