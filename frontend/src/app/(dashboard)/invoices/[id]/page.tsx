import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { InvoiceDetail, InvoiceSkeleton } from "@/features/finance/components/invoice-detail";

export const metadata: Metadata = { title: "Invoice" };

async function Detail({ params }: { params: PageProps<"/invoices/[id]">["params"] }) {
  const { id } = await params;
  return <InvoiceDetail id={id} />;
}

export default function InvoicePage({ params }: PageProps<"/invoices/[id]">) {
  return (
    <PermissionGate permission="invoices.view">
      <Suspense
        fallback={
          <>
            <PageHeader title="Invoice" />
            <InvoiceSkeleton />
          </>
        }
      >
        <Detail params={params} />
      </Suspense>
    </PermissionGate>
  );
}
