import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionGate } from "@/components/shared/permission-gate";
import { CollectionEditor, CollectionEditorSkeleton } from "@/features/catalog/components/collection-editor";

export const metadata: Metadata = { title: "Collection" };

async function Editor({ params }: { params: PageProps<"/collections/[id]">["params"] }) {
  const { id } = await params;
  return <CollectionEditor id={id} />;
}

export default function CollectionPage({ params }: PageProps<"/collections/[id]">) {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense fallback={<CollectionEditorSkeleton />}>
        <Editor params={params} />
      </Suspense>
    </PermissionGate>
  );
}
