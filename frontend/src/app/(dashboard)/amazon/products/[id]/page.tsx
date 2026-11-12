import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionGate } from "@/components/shared/permission-gate";
import { CompareSkeleton } from "@/features/amazon/components/compare-skeleton";
import { ProductCompareView } from "@/features/amazon/components/product-compare-view";

export const metadata: Metadata = { title: "Amazon comparison" };

async function Compare({ params }: { params: PageProps<"/amazon/products/[id]">["params"] }) {
  const { id } = await params;
  return <ProductCompareView id={id} />;
}

export default function AmazonProductPage({ params }: PageProps<"/amazon/products/[id]">) {
  return (
    <PermissionGate permission="amazon.view">
      <Suspense fallback={<CompareSkeleton />}>
        <Compare params={params} />
      </Suspense>
    </PermissionGate>
  );
}
