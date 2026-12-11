import { ArrowLeft } from "lucide-react";
import Link from "next/link";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";

/** A direct, permission-checked route with an explicit way back, including on a fresh visit. */
export function ToolPage({ title, description = "Preview and download what you make. Nothing is saved here when you leave.", children }: { title: string; description?: string; children: React.ReactNode }) {
  return (
    <PermissionGate permission="catalog.view">
      <Link href="/tools" className="mb-3 inline-flex min-h-11 items-center gap-2 text-sm text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring">
        <ArrowLeft aria-hidden className="size-4" strokeWidth={1.5} />
        All tools
      </Link>
      <PageHeader title={title} description={description} />
      {children}
    </PermissionGate>
  );
}
