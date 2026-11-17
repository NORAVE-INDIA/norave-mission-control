import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { ListsView } from "@/features/people/components/lists-view";

export const metadata: Metadata = { title: "Lists" };

export default function ListsPage() {
  return (
    <PermissionGate permission="people.view">
      <Suspense fallback={<PageHeader title="Lists" />}>
        <ListsView />
      </Suspense>
    </PermissionGate>
  );
}
