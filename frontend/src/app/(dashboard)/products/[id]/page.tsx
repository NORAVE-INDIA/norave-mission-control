import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionGate } from "@/components/shared/permission-gate";
import { ProductEditor } from "@/features/catalog/components/product-editor";
import { EditorSkeleton } from "@/features/catalog/components/editor-skeleton";

export const metadata: Metadata = { title: "Product" };

async function Editor({ params }: { params: PageProps<"/products/[id]">["params"] }) {
  const { id } = await params;
  return <ProductEditor id={id} />;
}

export default function ProductPage({ params }: PageProps<"/products/[id]">) {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense fallback={<EditorSkeleton />}>
        <Editor params={params} />
      </Suspense>
    </PermissionGate>
  );
}
