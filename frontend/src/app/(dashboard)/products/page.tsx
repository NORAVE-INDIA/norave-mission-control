import type { Metadata } from "next";
import { Suspense } from "react";

import { EntityTableSkeleton } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { ProductsView } from "@/features/catalog/components/products-view";

export const metadata: Metadata = { title: "Products" };

export default function ProductsPage() {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Products" />
            <div className="border border-border">
              <EntityTableSkeleton columns={6} />
            </div>
          </>
        }
      >
        <ProductsView />
      </Suspense>
    </PermissionGate>
  );
}
