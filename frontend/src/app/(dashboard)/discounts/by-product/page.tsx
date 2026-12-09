import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionGate } from "@/components/shared/permission-gate";
import { BoardSkeleton, CodeByProduct } from "@/features/catalog/components/code-by-product";

export const metadata: Metadata = { title: "Code by product" };

export default function CodeByProductPage() {
  return (
    <PermissionGate permission="catalog.view">
      {/* The board reads ?code= from the address, so it waits for it. */}
      <Suspense fallback={<BoardSkeleton />}>
        <CodeByProduct />
      </Suspense>
    </PermissionGate>
  );
}
