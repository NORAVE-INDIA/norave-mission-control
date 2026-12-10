import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { ReviewsView } from "@/features/reviews/components/reviews-view";

export const metadata: Metadata = { title: "Reviews" };

export default function ReviewsPage() {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense fallback={<PageHeader title="Reviews" />}>
        <ReviewsView />
      </Suspense>
    </PermissionGate>
  );
}
