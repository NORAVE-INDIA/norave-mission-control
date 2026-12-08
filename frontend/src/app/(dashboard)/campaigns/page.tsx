import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { CampaignsSkeleton, CampaignsView } from "@/features/campaigns/components/campaigns-view";

export const metadata: Metadata = { title: "Campaigns" };

export default function CampaignsPage() {
  return (
    <PermissionGate permission="campaigns.view">
      {/* The view reads the address (search, which campaign is open, a new one), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Campaigns" />
            <CampaignsSkeleton />
          </>
        }
      >
        <CampaignsView />
      </Suspense>
    </PermissionGate>
  );
}
