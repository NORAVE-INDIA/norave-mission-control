"use client";

import { ArrowLeft, FileText } from "lucide-react";
import Link from "next/link";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { PublishStatus } from "@/components/shared/publish-status";
import { Button, buttonVariants } from "@/components/ui/button";
import { useSite } from "@/features/site/api/hooks";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { HOME_ID } from "../lib/pages-form";
import { PageEditor } from "./page-editor";
import { PageEditorSkeleton } from "./pages-skeleton";

/** The page editing screen: loads the site draft, finds the page by its id, then shows the editor. */
export function PageEditorView({ id }: { id: string }) {
  const site = useSite();
  const page = site.data?.pages.list.find((p) => p.id === id);
  const found = id === HOME_ID || Boolean(page);
  const live = (site.data?.published_version ?? 0) > 0;
  const back = (
    <Link href="/pages" className={cn(buttonVariants({ variant: "ghost" }), "h-11 px-3 sm:h-9")}>
      <ArrowLeft aria-hidden strokeWidth={1.5} />
      All pages
    </Link>
  );
  return (
    <>
      <PageHeader
        title={id === HOME_ID ? "Home page" : (page?.title.trim() || (site.data && !page ? "Page not found" : "Page"))}
        description={id === HOME_ID ? "The sections the front of the store is built from." : "A page of sections on the store."}
        action={site.data && found ? <PublishStatus status={live ? "active" : "draft"} hasChanges={site.data.draft_revision != null} /> : back}
      />
      {site.isPending ? (
        <PageEditorSkeleton isHome={id === HOME_ID} />
      ) : site.isError ? (
        <div className="border border-border">
          <EmptyState icon={FileText} title="The page did not load" text={errorMessage(site.error)} action={<Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void site.refetch()}>Try again</Button>} />
        </div>
      ) : !found ? (
        <div className="border border-border">
          <EmptyState icon={FileText} title="There is no page like this" text="It may have been deleted. Choose a page from the list." />
        </div>
      ) : (
        <>
          <div className="mb-4">{back}</div>
          <PageEditor site={site.data} id={id} />
        </>
      )}
    </>
  );
}
