import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { VendorsSkeleton, VendorsView } from "@/features/finance/components/vendors-view";

export const metadata: Metadata = { title: "Vendors" };

/** Vendors (Phase 11a): owners, admins, finance, operations and every partner. */
export default function VendorsPage() {
  return (
    <PermissionGate permission="vendors.view">
      {/* The view reads the address (the search, the open vendor), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Vendors" />
            <VendorsSkeleton />
          </>
        }
      >
        <VendorsView />
      </Suspense>
    </PermissionGate>
  );
}
