import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { TeamView } from "@/features/team/components/team-view";

export const metadata: Metadata = { title: "Team" };

export default function TeamPage() {
  return (
    <PermissionGate permission="team.view">
      <TeamView />
    </PermissionGate>
  );
}
