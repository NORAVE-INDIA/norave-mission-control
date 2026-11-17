import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { PeopleView } from "@/features/people/components/people-view";

export const metadata: Metadata = { title: "People" };

export default function PeoplePage() {
  return (
    <PermissionGate permission="people.view">
      <Suspense fallback={<PageHeader title="People" />}>
        <PeopleView />
      </Suspense>
    </PermissionGate>
  );
}
