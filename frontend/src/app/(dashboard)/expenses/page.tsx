import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { ExpensesSkeleton, ExpensesView } from "@/features/finance/components/expenses-view";

export const metadata: Metadata = { title: "Expenses" };

export default function ExpensesPage() {
  return (
    <PermissionGate permission="expenses.view">
      {/* The view reads the address (month, filters, the open expense), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Expenses" />
            <ExpensesSkeleton />
          </>
        }
      >
        <ExpensesView />
      </Suspense>
    </PermissionGate>
  );
}
