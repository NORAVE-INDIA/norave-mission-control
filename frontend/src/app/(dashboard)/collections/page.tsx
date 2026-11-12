import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { CollectionsSkeleton, CollectionsView } from "@/features/catalog/components/collections-view";

export const metadata: Metadata = { title: "Collections" };

export default function CollectionsPage() {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Collections" />
            <CollectionsSkeleton />
          </>
        }
      >
        <CollectionsView />
      </Suspense>
    </PermissionGate>
  );
}
