"use client";

import { BookOpen, CloudUpload, EyeOff, FileText, Home, Mars, PenLine, Plus, Users, Venus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Reveal } from "@/components/shared/reveal";
import { TitleIcon } from "@/components/shared/title-icon";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { useSite } from "@/features/site/api/hooks";
import type { PageDoc } from "@/features/site/api/schemas";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { cn } from "@/lib/utils";

import { usePagesSave } from "../api/hooks";
import { blankPage, HOME_ID, WOMEN_ID, mapPagesError, toPagesForm } from "../lib/pages-form";
import { LIMITS } from "../lib/sections";
import { NewPageDialog } from "./new-page-dialog";
import { PagesListSkeleton } from "./pages-skeleton";

const count = (n: number) => `${n} ${n === 1 ? "section" : "sections"}`;

function Row({ href, icon: Icon, title, line, badges }: { href: string; icon: typeof FileText; title: string; line: string; badges?: React.ReactNode }) {
  // A role that only looks opens the page to read it, so the button says so.
  const action = useSession().can("content.edit") ? "Edit" : "View";
  return (
    <li>
      {/* The row itself is the link, so a tap anywhere on it opens the page. */}
      <Link href={href} aria-label={`${action} ${title}`} className="group flex min-w-0 items-center gap-3 px-4 py-3 -outline-offset-2 transition-colors duration-(--duration-fast) hover:bg-surface focus-visible:outline-2 focus-visible:outline-ring sm:px-5">
        <Icon aria-hidden strokeWidth={1.5} className="size-5 shrink-0 text-muted-foreground" />
        <span className="min-w-0 flex-1">
          <span className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
            <span className="min-w-0 truncate">{title}</span>
            {badges}
          </span>
          <span className="block truncate text-sm text-muted-foreground">{line}</span>
        </span>
        <span aria-hidden className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4 group-hover:bg-muted sm:h-9")}>{action}</span>
      </Link>
    </li>
  );
}

function PageRow({ page }: { page: PageDoc }) {
  const { story } = page;
  // A story says its day, as the Journal does; any other page its address.
  const where = story?.on ? (story.date ? formatDay(story.date) : "Dated the day you publish") : `/pages/${page.slug}`;
  return <Row href={`/pages/${page.id}`} icon={story?.on ? BookOpen : FileText} title={page.title.trim() || "Untitled page"} line={`${where} · ${count(page.sections.length)}`} badges={<PageMarks page={page} />} />;
}

/** The marks beside a page: whose Journal a story is in, and whether the page is hidden. Both Journals need no mark. */
function PageMarks({ page }: { page: PageDoc }) {
  const side = page.story?.on ? page.story.side : "";
  return (
    <>
      {side === "women" ? <Badge variant="outline"><Venus aria-hidden />Women</Badge> : side === "men" ? <Badge variant="outline"><Mars aria-hidden />Men</Badge> : null}
      {page.hidden ? <Badge variant="outline">Hidden</Badge> : null}
    </>
  );
}

/** Newest first, as the Journal shows them; a story still without a day will be the newest. */
const byDay = (a: PageDoc, b: PageDoc) => (b.story?.date || "9999").localeCompare(a.story?.date || "9999");

/** The Pages list: the home page first, then every page, then the Journal's stories under their own heading, and a button to make a new one. */
export function PagesView() {
  const site = useSite();
  const { can } = useSession();
  const router = useRouter();
  const { save, isPending } = usePagesSave();
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pages = site.data?.pages;
  const womens = pages?.women.sections ?? [];
  const state = site.data?.women.state;
  const stories = pages?.list.filter((p) => p.story?.on).sort(byDay) ?? [];
  const others = pages?.list.filter((p) => !p.story?.on) ?? [];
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
        description="The front pages and the other pages of the store, each built from sections."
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
        <div className="grid gap-8">
          <ul aria-label="Pages" className="divide-y divide-border border border-border">
            <Row href={`/pages/${HOME_ID}`} icon={Home} title="Home page" line={pages && pages.home.sections.length > 0 ? `The front of the store · ${count(pages.home.sections.length)}` : "The front of the store · Uses the home text set in Site"} />
            <Row
              href={`/pages/${WOMEN_ID}`}
              icon={Venus}
              title="Women's front page"
              line={`The front of the women's side · ${womens.length > 0 ? count(womens.length) : "Its usual sections"}`}
              badges={state === "everyone" ? null : <Badge variant="outline">{state === "team" ? <Users aria-hidden /> : <EyeOff aria-hidden />}{state === "team" ? "Team only" : "Off"}</Badge>}
            />
            {others.map((p) => <PageRow key={p.id} page={p} />)}
            {others.length === 0 ? <li className="px-4 py-6 text-sm text-muted-foreground sm:px-5">No other pages yet. Make one for your story, shipping or care advice.</li> : null}
          </ul>
          {stories.length > 0 ? (
            <section aria-labelledby="journal-title" className="grid gap-3">
              <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
                <h2 id="journal-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={BookOpen} />Journal</h2>
                <Link href="/site?part=words#frame" className="inline-flex min-h-11 items-center gap-1.5 text-sm text-foreground underline-offset-4 outline-none hover:underline focus-visible:underline sm:min-h-9">
                  <PenLine aria-hidden strokeWidth={1.5} className="size-3.5" />
                  {can("content.edit") ? "Write the line under its title" : "See the line under its title"}
                </Link>
              </div>
              <ul aria-label="Journal stories" className="divide-y divide-border border border-border">
                {stories.map((p) => <PageRow key={p.id} page={p} />)}
              </ul>
            </section>
          ) : null}
        </div>
      )}
      <NewPageDialog open={creating} onOpenChange={(o) => { setCreating(o); if (!o) setError(null); }} taken={pages?.list.map((p) => p.slug) ?? []} pending={isPending} error={error} onCreate={create} />
    </>
  );
}
