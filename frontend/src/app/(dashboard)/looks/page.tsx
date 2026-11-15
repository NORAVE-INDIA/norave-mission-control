import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { LooksSkeleton, LooksView } from "@/features/catalog/components/looks-view";

export const metadata: Metadata = { title: "Lookbook" };

export default function LooksPage() {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Lookbook" />
            <LooksSkeleton />
          </>
        }
      >
        <LooksView />
      </Suspense>
    </PermissionGate>
  );
}
