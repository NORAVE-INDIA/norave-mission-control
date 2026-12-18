"use client";

import { PanelsTopLeft } from "lucide-react";
import { useSearchParams } from "next/navigation";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { MarkAllSeen } from "@/features/news/components/news-bits";
import { PublishStatus } from "@/components/shared/publish-status";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { useSite } from "../api/hooks";
import { readPart } from "../lib/site-parts";
import { SiteEditor } from "./site-editor";
import { SiteSkeleton } from "./site-skeleton";

/** The Site page: loads the document, then shows the hub or a part of it, or a calm message when it did not load. */
export function SiteView() {
  const site = useSite();
  const hub = readPart(useSearchParams().get("part")) === null;
  const live = (site.data?.published_version ?? 0) > 0;
  return (
    <>
      <PageHeader
        title="Site"
        description={live && site.data ? `Version ${site.data.published_version} is on the store since ${formatStamp(site.data.published_at)}.` : "Every word, link and look of the store, in one draft with one Publish."}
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
        <SiteSkeleton hub={hub} />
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
