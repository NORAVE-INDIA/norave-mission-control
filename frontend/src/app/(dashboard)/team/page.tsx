import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { TeamView } from "@/features/team/components/team-view";

export const metadata: Metadata = { title: "Team" };

export default function TeamPage() {
  return (
    <PermissionGate permission="team.view">
      <Suspense fallback={<PageHeader title="Team" />}>
        <TeamView />
      </Suspense>
    </PermissionGate>
  );
}
