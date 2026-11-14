import type { Metadata } from "next";

import { PermissionGate } from "@/components/shared/permission-gate";
import { PageEditorView } from "@/features/pages/components/page-editor-view";

export const metadata: Metadata = { title: "Edit page" };

export default async function EditPagePage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return (
    <PermissionGate permission="content.view">
      <PageEditorView id={id} />
    </PermissionGate>
  );
}
