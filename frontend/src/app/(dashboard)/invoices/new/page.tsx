import type { Metadata } from "next";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { InvoiceEditor } from "@/features/finance/components/invoice-editor";

export const metadata: Metadata = { title: "New invoice" };

export default async function NewInvoicePage({ searchParams }: PageProps<"/invoices/new">) {
  const { source } = await searchParams;
  return (
    <PermissionGate permission="invoices.issue">
      <PageHeader title="New invoice" description="Fill it in, save it as a draft or issue it. It gets its number when it is issued." />
      <InvoiceEditor invoice={null} initialSource={typeof source === "string" ? source : undefined} />
    </PermissionGate>
  );
}
