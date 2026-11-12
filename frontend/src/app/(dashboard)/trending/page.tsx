import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { TrendingView } from "@/features/catalog/components/trending-view";

export const metadata: Metadata = { title: "Trending" };

export default function TrendingPage() {
  return (
    <PermissionGate permission="catalog.view">
      <TrendingView />
    </PermissionGate>
  );
}
