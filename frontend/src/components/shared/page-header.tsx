import type { LucideIcon } from "lucide-react";

import { BrandRule } from "@/components/brand/brand-rule";
import { PageMark, PageNote } from "@/components/shared/page-header-parts";

/** `icon` only for a page outside the menu; menu pages take their menu icon on their own. */
export function PageHeader({ title, description, action, icon }: { title: string; description?: string; action?: React.ReactNode; icon?: LucideIcon }) {
  return (
    <div className="mb-6 flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end sm:justify-between lg:mb-8">
      {/* The words shrink first; the buttons move to their own line only when the words would get narrower than 20rem. */}
      <div className="flex min-w-0 flex-1 flex-col gap-1 sm:basis-80">
        <div className="flex min-w-0 items-center gap-3">
          <PageMark icon={icon} />
          <h1 className="min-w-0 font-luxe text-3xl break-words leading-tight font-normal text-foreground sm:text-4xl">{title}</h1>
        </div>
        <BrandRule className="mt-1 max-w-24 text-foreground" />
        {description ? <PageNote text={description} /> : null}
      </div>
      {action ? <div className="max-w-full shrink-0">{action}</div> : null}
    </div>
  );
}
