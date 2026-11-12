import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { SellerView } from "@/features/finance/components/seller-view";

export const metadata: Metadata = { title: "Seller details" };

export default function SellerPage() {
  return (
    <PermissionGate permission="seller.view">
      <SellerView />
    </PermissionGate>
  );
}
