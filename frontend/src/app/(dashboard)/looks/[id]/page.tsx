import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionGate } from "@/components/shared/permission-gate";
import { LookEditor, LookEditorSkeleton } from "@/features/catalog/components/look-editor";

export const metadata: Metadata = { title: "Look" };

async function Editor({ params }: { params: PageProps<"/looks/[id]">["params"] }) {
  const { id } = await params;
  return <LookEditor id={id} />;
}

export default function LookPage({ params }: PageProps<"/looks/[id]">) {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense fallback={<LookEditorSkeleton />}>
        <Editor params={params} />
      </Suspense>
    </PermissionGate>
  );
}
