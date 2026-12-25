"use client";

import { CloudUpload, FileText, Home, Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Reveal } from "@/components/shared/reveal";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { useSite } from "@/features/site/api/hooks";
import type { PageDoc } from "@/features/site/api/schemas";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { usePagesSave } from "../api/hooks";
import { blankPage, HOME_ID, mapPagesError, toPagesForm } from "../lib/pages-form";
import { LIMITS } from "../lib/sections";
import { NewPageDialog } from "./new-page-dialog";
import { PagesListSkeleton } from "./pages-skeleton";

const count = (n: number) => `${n} ${n === 1 ? "section" : "sections"}`;

function Row({ href, icon: Icon, title, line, badges }: { href: string; icon: typeof FileText; title: string; line: string; badges?: React.ReactNode }) {
  // A role that only looks opens the page to read it, so the button says so.
  const action = useSession().can("content.edit") ? "Edit" : "View";
  return (
    <li className="flex min-w-0 items-center gap-3 px-4 py-3 sm:px-5">
      <Icon aria-hidden strokeWidth={1.5} className="size-5 shrink-0 text-muted-foreground" />
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
          <span className="min-w-0 truncate">{title}</span>
          {badges}
        </p>
        <p className="truncate text-sm text-muted-foreground">{line}</p>
      </div>
      <Link href={href} aria-label={`${action} ${title}`} className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4 sm:h-9")}>
        {action}
      </Link>
    </li>
  );
}

function PageRow({ page }: { page: PageDoc }) {
  return <Row href={`/pages/${page.id}`} icon={FileText} title={page.title.trim() || "Untitled page"} line={`/pages/${page.slug} · ${count(page.sections.length)}`} badges={<>{page.story?.on ? <Badge variant="outline">Journal</Badge> : null}{page.hidden ? <Badge variant="outline">Hidden</Badge> : null}</>} />;
}

/** The Pages list: the home page first, then every page, and a button to make a new one. */
export function PagesView() {
  const site = useSite();
  const { can } = useSession();
  const router = useRouter();
  const { save, isPending } = usePagesSave();
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pages = site.data?.pages;
  const full = (pages?.list.length ?? 0) >= LIMITS.pages;

  const create = (title: string, slug: string, done: () => void) => {
    if (!site.data) return;
    const values = toPagesForm(site.data);
    const page = { ...blankPage(title, slug), hidden: true };
    setError(null);
    save({ ...values, list: [...values.list, page] }, site.data.draft_revision ?? null, {
      onSuccess: () => {
        // The form closes first: this list stays alive behind the new page, so Back must not find it open.
        done();
        router.push(`/pages/${page.id}`);
      },
      onError: (e) => setError(e instanceof ApiError && e.code === "STALE_VERSION" ? "Someone else changed the site content. Reload this page and try again." : (mapPagesError(e, values, page.id).rest ?? "The page could not be created. Check the title and web address.")),
    });
  };

  return (
    <>
      <PageHeader
        title="Pages"
        description="The home page and the other pages of the store, each built from sections."
        action={
          site.data && can("content.edit") ? (
            <Button type="button" className="h-11 px-4 sm:h-9" disabled={full} title={full ? `The store can have up to ${LIMITS.pages} pages.` : undefined} onClick={() => setCreating(true)}>
              <Plus aria-hidden strokeWidth={1.5} />
              New page
            </Button>
          ) : undefined
        }
      />
      {/* A deleted or changed page stays on the store until someone publishes, so the list says so and leads there. */}
      <Reveal show={site.data?.draft_revision != null}>
        <div role="status" className="mb-4 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border border-border bg-surface px-4 py-3 sm:px-5">
          <p className="flex items-center gap-2 text-sm text-foreground">
            <CloudUpload aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground" />
            Saved changes are not on the store yet.
          </p>
          {can("publish.run") ? (
            <Link href="/site?publish=1" className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4 sm:h-9")}>
              <CloudUpload aria-hidden strokeWidth={1.5} />
              Review and publish
            </Link>
          ) : (
            <p className="text-sm text-muted-foreground">An owner, admin or editor publishes them.</p>
          )}
        </div>
      </Reveal>
      {site.isPending ? (
        <PagesListSkeleton />
      ) : site.isError ? (
        <div className="border border-border">
          <EmptyState icon={FileText} title="The pages did not load" text={errorMessage(site.error)} action={<Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void site.refetch()}>Try again</Button>} />
        </div>
      ) : (
        <ul aria-label="Pages" className="divide-y divide-border border border-border">
          <Row href={`/pages/${HOME_ID}`} icon={Home} title="Home page" line={pages && pages.home.sections.length > 0 ? `The front of the store · ${count(pages.home.sections.length)}` : "The front of the store · Uses the home text set in Site"} />
          {pages?.list.map((p) => <PageRow key={p.id} page={p} />)}
          {pages?.list.length === 0 ? <li className="px-4 py-6 text-sm text-muted-foreground sm:px-5">No other pages yet. Make one for your story, shipping or care advice.</li> : null}
        </ul>
      )}
      <NewPageDialog open={creating} onOpenChange={(o) => { setCreating(o); if (!o) setError(null); }} taken={pages?.list.map((p) => p.slug) ?? []} pending={isPending} error={error} onCreate={create} />
    </>
  );
}
