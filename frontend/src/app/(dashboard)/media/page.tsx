import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { MediaGridSkeleton } from "@/features/media/components/media-grid";
import { MediaView } from "@/features/media/components/media-view";

export const metadata: Metadata = { title: "Media" };

export default function MediaPage() {
  return (
    <PermissionGate permission="media.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Media" />
            <MediaGridSkeleton />
          </>
        }
      >
        <MediaView />
      </Suspense>
    </PermissionGate>
  );
}
