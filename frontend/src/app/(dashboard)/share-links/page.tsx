import type { Metadata } from "next";
import { Suspense } from "react";

import { EntityTableSkeleton } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { ShareLinksView } from "@/features/catalog/components/share-links-view";

export const metadata: Metadata = { title: "Share links" };

export default function ShareLinksPage() {
  return (
    <PermissionGate permission="catalog.view">
      {/* The view reads the address (which link is open, a new one), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Share links" />
            <div className="border border-border">
              <EntityTableSkeleton columns={5} />
            </div>
          </>
        }
      >
        <ShareLinksView />
      </Suspense>
    </PermissionGate>
  );
}
