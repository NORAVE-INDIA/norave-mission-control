import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionGate } from "@/components/shared/permission-gate";
import { CampaignPage, CampaignPageSkeleton } from "@/features/campaigns/components/campaign-page";

export const metadata: Metadata = { title: "Campaign" };

async function Page({ params }: { params: PageProps<"/campaigns/[id]">["params"] }) {
  const { id } = await params;
  return <CampaignPage id={id} />;
}

export default function CampaignRoute({ params }: PageProps<"/campaigns/[id]">) {
  return (
    <PermissionGate permission="campaigns.view">
      <Suspense fallback={<CampaignPageSkeleton />}>
        <Page params={params} />
      </Suspense>
    </PermissionGate>
  );
}
