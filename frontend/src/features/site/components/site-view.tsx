"use client";

import { PanelsTopLeft } from "lucide-react";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { MarkAllSeen } from "@/features/news/components/news-bits";
import { PublishStatus } from "@/components/shared/publish-status";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { useSite } from "../api/hooks";
import { SiteEditor } from "./site-editor";
import { SiteSkeleton } from "./site-skeleton";

/** The Site content page: loads the document, then shows the editor, or a calm message when it did not load. */
export function SiteView() {
  const site = useSite();
  const live = (site.data?.published_version ?? 0) > 0;
  return (
    <>
      <PageHeader
        title="Site content"
        description={live && site.data ? `Version ${site.data.published_version} is on the store since ${formatStamp(site.data.published_at)}.` : "The words and photograph at the top of the store's home page."}
        action={
          site.data ? (
            <div className="flex items-center gap-2">
              <MarkAllSeen tab="/site" />
              <PublishStatus status={live ? "active" : "draft"} hasChanges={site.data.draft_revision != null} />
            </div>
          ) : undefined
        }
      />
      {site.isPending ? (
        <SiteSkeleton />
      ) : site.isError ? (
        <div className="border border-border">
          <EmptyState icon={PanelsTopLeft} title="The site content did not load" text={errorMessage(site.error)} action={<Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void site.refetch()}>Try again</Button>} />
        </div>
      ) : (
        <SiteEditor site={site.data} />
      )}
    </>
  );
}
