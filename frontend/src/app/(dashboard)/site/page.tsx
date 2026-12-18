import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { SiteView } from "@/features/site/components/site-view";

export const metadata: Metadata = { title: "Site" };

export default function SitePage() {
  return (
    <PermissionGate permission="content.view">
      <SiteView />
    </PermissionGate>
  );
}
