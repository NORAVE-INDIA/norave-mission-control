import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { TrendingSkeleton, TrendingView } from "@/features/catalog/components/trending-view";

export const metadata: Metadata = { title: "Trending" };

export default function TrendingPage() {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Trending" />
            <TrendingSkeleton />
          </>
        }
      >
        <TrendingView />
      </Suspense>
    </PermissionGate>
  );
}
