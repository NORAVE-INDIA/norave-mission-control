import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { PayoutsSkeleton, PayoutsView } from "@/features/finance/components/payouts-view";

export const metadata: Metadata = { title: "Razorpay payouts" };

/** Razorpay payouts (Phase 10): owners, admins and finance. */
export default function PayoutsPage() {
  return (
    <PermissionGate permission="money.view">
      {/* The view reads the address (the month, the open payout), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Razorpay payouts" />
            <PayoutsSkeleton />
          </>
        }
      >
        <PayoutsView />
      </Suspense>
    </PermissionGate>
  );
}
