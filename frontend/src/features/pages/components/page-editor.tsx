"use client";

import { useQueryClient } from "@tanstack/react-query";
import { LayoutList, Newspaper, Plus, Settings2, Sparkles, Venus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Button } from "@/components/ui/button";
import { useProducts } from "@/features/catalog/api/hooks";
import { useUnsavedGuard } from "@/features/catalog/lib/unsaved-guard";
import { DEFAULT_FILTERS } from "@/features/catalog/lib/product-filters";
import { useSession } from "@/features/auth/components/session-provider";
import { PublishDialogs } from "@/features/publish/components/publish-dialogs";
import type { Ask, PublishFacts } from "@/features/publish/lib/facts";
import { reloadSite } from "@/features/site/api/hooks";
import type { Site } from "@/features/site/api/schemas";
import { PreviewButton } from "@/features/site/components/preview-button";
import { SiteBar } from "@/features/site/components/site-bar";
import { usePublishParam } from "@/features/site/lib/use-publish-param";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { ApiError } from "@/lib/api/client";

import { usePagesSave } from "../api/hooks";
import { blankSection, legacyStarter, mapPagesError, pageKind, samePages, sectionsOf, toPagesForm, validatePage, withPage, withSections, womenStarter, type PageErrors, type PagesValues, type SectionValue } from "../lib/pages-form";
import { type SectionType } from "../lib/sections";
import { AddSectionSheet } from "./add-section-sheet";
import { OnWomensPage } from "./section-fields";
import { PageSettings } from "./page-settings";
import { PartnersSwitch } from "./partners-switch";
import { InStory } from "./section-image-field";
import { SectionList } from "./section-list";
import { StorySettings } from "./story-settings";

const SAVE_NOTE = "Some fields need a look. They are marked above.";

function jumpToReadiness() {
  document.getElementById("pages-readiness")?.scrollIntoView({ behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "center" });
}

/** Under the sections of each kind of page: what they are, a link to what else shapes it, and what the store shows while there are none. */
const ABOUT = {
  home: { line: "What the home page shows, from top to bottom.", empty: "The home page has no sections yet, so the store shows the home text set in Site.", start: "Use the home text as sections" },
  women: { line: "What the women's front page shows, from top to bottom.", empty: "This page has no sections yet, so the store shows the opening, the rail, the Lookbook and the shop.", start: "Use those as sections" },
  page: { line: "What this page shows, from top to bottom.", empty: "This page has no sections yet.", start: null },
};
const LINK = "inline-flex min-h-11 items-center gap-1.5 text-sm text-foreground underline-offset-4 outline-none hover:underline focus-visible:underline sm:min-h-9";

/** The settings, the sections and the bar for one page, or for a front page when `id` is "home" or "women". */
export function PageEditor({ site, id }: { site: Site; id: string }) {
  const { can } = useSession();
  const qc = useQueryClient();
  const router = useRouter();
  const server = useMemo(() => toPagesForm(site), [site]);
  const serverRevision = site.draft_revision ?? null;
  // What the form was loaded or last saved from. A reload that brings someone else's save never moves it while
  // there is typed text, so a save always names the revision the person was looking at.
  const [base, setBase] = useState({ values: server, revision: serverRevision });
  const [values, setValues] = useState<PagesValues>(server);
  const canEdit = can("content.edit");
  const dirty = canEdit && !samePages(values, base.values);
  if (!dirty && (!samePages(server, base.values) || serverRevision !== base.revision)) {
    // Syncing to a newer server copy while the form is untouched, so there is nothing of the person's to lose.
    setBase({ values: server, revision: serverRevision });
    setValues(server);
  }

  const { save, isPending } = usePagesSave();
  const guard = useUnsavedGuard(dirty);
  const [attempted, setAttempted] = useState(false);
  const [apiErrors, setApiErrors] = useState<PageErrors>({});
  const [other, setOther] = useState<string[]>([]);
  const [problem, setProblem] = useState<string | null>(null);
  const [stale, setStale] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [ask, setAsk] = useState<Ask | null>(null);
  const [adding, setAdding] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [justAdded, setJustAdded] = useState<string | null>(null);
  const [notice, showNotice] = useTransientMessage(4000);

  const kind = pageKind(id);
  const isHome = kind === "home";
  const about = ABOUT[kind];
  const page = kind !== "page" ? null : (values.list.find((p) => p.id === id) ?? null);
  const sections = sectionsOf(values, id) ?? [];
  const live = useMemo(() => validatePage(values, id), [values, id]);
  const shown: PageErrors = { ...(attempted ? live : {}), ...apiErrors };
  const disabled = !canEdit || isPending;

  // The product the store features first, for "Use the home text as sections".
  const needStarter = isHome && sections.length === 0;
  const products = useProducts({ ...DEFAULT_FILTERS, size: 10, status: "active" }, needStarter);

  useEffect(() => {
    if (justAdded) document.querySelector(`[data-section-id="${CSS.escape(justAdded)}"]`)?.scrollIntoView?.({ block: "nearest" });
  }, [justAdded]);

  const clearErrors = () => {
    setApiErrors({});
    setOther([]);
    setProblem(null);
  };
  const setSections = (next: SectionValue[]) => {
    setValues((v) => withSections(v, id, next));
    clearErrors();
  };
  const changePage = (patch: Parameters<typeof withPage>[2]) => {
    setValues((v) => withPage(v, id, patch));
    clearErrors();
  };
  const reset = (s: Site) => setBase({ values: toPagesForm(s), revision: s.draft_revision ?? null });

  /** Saves the draft. `done` hears whether it worked, for "Preview on the store" which saves first. */
  const doSave = (done?: (saved: boolean) => void) => {
    setAttempted(true);
    setProblem(null);
    if (Object.keys(live).length > 0) {
      setProblem(SAVE_NOTE);
      done?.(false);
      return;
    }
    save(values, base.revision, {
      onSuccess: (s) => {
        reset(s);
        setValues(toPagesForm(s));
        setAttempted(false);
        setJustAdded(null);
        showNotice("Draft saved");
        done?.(true);
      },
      onError: (e) => {
        done?.(false);
        if (e instanceof ApiError && e.code === "STALE_VERSION") return setStale(true);
        const mapped = mapPagesError(e, values, id);
        setApiErrors(mapped.errors);
        setOther(mapped.other);
        setProblem(mapped.rest ?? SAVE_NOTE);
      },
    });
  };

  const removePage = () => {
    const next: PagesValues = { ...values, list: values.list.filter((p) => p.id !== id) };
    save(next, base.revision, {
      onSuccess: (s) => {
        reset(s);
        setValues(toPagesForm(s));
        router.push("/pages");
      },
      onError: (e) => {
        setRemoving(false);
        if (e instanceof ApiError && e.code === "STALE_VERSION") return setStale(true);
        setProblem(mapPagesError(e, values, id).rest ?? SAVE_NOTE);
      },
    });
  };

  const reload = async () => {
    setReloading(true);
    try {
      const fresh = await reloadSite(qc);
      reset(fresh);
      setValues(toPagesForm(fresh));
      clearErrors();
    } finally {
      setReloading(false);
      setStale(false);
    }
  };

  const hasDraft = base.revision !== null;
  const facts: PublishFacts = {
    target: { kind: "site" },
    name: "Site content",
    status: (site.published_version ?? 0) > 0 ? "active" : "draft",
    deleted: false,
    publishedVersion: site.published_version ?? 0,
    hasChanges: hasDraft,
    version: base.revision ?? 0,
    lock: { revision: base.revision ?? 0 },
    readiness: site.readiness,
    dirty,
  };
  const publishReason = dirty ? "Save the draft first, then publish." : !hasDraft ? "There are no changes to publish." : null;
  usePublishParam(can("publish.run") && hasDraft && !dirty, () => setAsk("publish"));
  const pageReadiness = site.readiness.filter((i) => i.section === "pages");

  if (kind === "page" && !page) return null;
  return (
    <>
      <div className="grid gap-4">
        {!canEdit ? (
          <div role="status" className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
            Your role can look at the pages but not change them.
          </div>
        ) : null}
        {notice ? (
          <p role="status" className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
            {notice}
          </p>
        ) : null}
        {other.length > 0 ? (
          <div role="alert" className="border border-border bg-surface px-4 py-3 text-sm text-danger">
            {other.map((m) => (
              <p key={m}>{m}</p>
            ))}
            <p className="mt-1 text-muted-foreground">These are on another page. Open it from the Pages list to fix them.</p>
          </div>
        ) : null}
      </div>
      <div className="mt-4 grid max-w-4xl gap-6 pb-6">
        {page ? (
          <section aria-labelledby="page-settings-title" className="border border-border bg-background">
            <header className="border-b border-border px-4 py-3 sm:px-5">
              <h2 id="page-settings-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Settings2} />Page details</h2>
              <p className="mt-0.5 text-sm text-muted-foreground">The name, web address and search results of this page.</p>
            </header>
            <div className="p-4 sm:p-5">
              <PageSettings page={page} errors={shown} disabled={disabled} onChange={changePage} />
            </div>
          </section>
        ) : null}
        {page ? (
          <section aria-labelledby="page-story-title" className="border border-border bg-background">
            <header className="border-b border-border px-4 py-3 sm:px-5">
              <h2 id="page-story-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Newspaper} />Journal</h2>
              <p className="mt-0.5 text-sm text-muted-foreground">Guides and stories people can read on the store, newest first.</p>
            </header>
            <div className="p-4 sm:p-5">
              <StorySettings page={page} errors={shown} disabled={disabled} onChange={(patch) => changePage({ story: { ...page.story, ...patch } })} />
            </div>
          </section>
        ) : null}
        <section aria-labelledby="page-sections-title" className="border border-border bg-background">
          <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-4 py-3 sm:px-5">
            <div className="min-w-0">
              <h2 id="page-sections-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={LayoutList} />Sections</h2>
              <p className="mt-0.5 text-sm text-muted-foreground">{about.line}</p>
              {isHome ? <p className="mt-0.5 text-sm text-muted-foreground">While the Christmas or New Year look runs, its own words stand in for the opening&apos;s.</p> : null}
              {isHome ? (
                <Link href="/site?part=season" className={LINK}>
                  <Sparkles aria-hidden strokeWidth={1.5} className="size-3.5 text-muted-foreground" />
                  The Christmas and New Year look
                </Link>
              ) : null}
              {kind === "women" ? (
                <Link href="/site?part=women" className={LINK}>
                  <Venus aria-hidden strokeWidth={1.5} className="size-3.5 text-muted-foreground" />
                  Who sees the women&apos;s side, its menu and its colours
                </Link>
              ) : null}
            </div>
            {canEdit ? (
              <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={isPending} onClick={() => setAdding(true)}>
                <Plus aria-hidden strokeWidth={1.5} />
                Add section
              </Button>
            ) : null}
          </header>
          <div className="grid gap-4 p-4 sm:p-5">
            {shown.sections ? (
              <p role="alert" className="text-sm text-danger">
                {shown.sections}
              </p>
            ) : null}
            <PartnersSwitch sections={sections} disabled={disabled} onChange={setSections} />
            {sections.length > 0 ? (
              <InStory value={page?.story.on ?? false}>
                <OnWomensPage value={kind === "women"}>
                  <SectionList sections={sections} errors={shown} disabled={!canEdit} pending={isPending} justAdded={justAdded} home={isHome} onChange={setSections} />
                </OnWomensPage>
              </InStory>
            ) : (
              <div className="grid justify-items-start gap-3 text-sm text-muted-foreground">
                <p>{about.empty}</p>
                {about.start && canEdit ? (
                  <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={needStarter && products.isPending} onClick={() => setSections(isHome ? legacyStarter(site.home, products.data?.items[0]?.slug ?? null) : womenStarter(site.women.title))}>
                    {about.start}
                  </Button>
                ) : null}
              </div>
            )}
          </div>
        </section>
        {pageReadiness.length > 0 ? (
          <ul id="pages-readiness" aria-label="Before publishing" tabIndex={-1} className="border border-border px-4 py-2 text-sm outline-none">
            {pageReadiness.map((i) => (
              <li key={`${i.code}-${i.message}`} className={i.level === "required" ? "py-1.5 font-medium text-foreground" : "py-1.5 text-muted-foreground"}>
                {i.message}
              </li>
            ))}
          </ul>
        ) : null}
        {page && canEdit ? (
          <div>
            <Button type="button" variant="ghost" className="h-11 px-3 text-danger sm:h-9" disabled={isPending} onClick={() => setRemoving(true)}>
              Delete this page
            </Button>
          </div>
        ) : null}
      </div>
      <SiteBar
        dirty={dirty}
        saving={isPending}
        hasDraft={hasDraft}
        canEdit={canEdit}
        canPublish={can("publish.run")}
        problem={problem}
        publishReason={publishReason}
        previewSlot={<PreviewButton women={kind === "women"} canEdit={canEdit} dirty={dirty} hasDraft={hasDraft} disabled={isPending} ensureSaved={() => new Promise<boolean>((done) => doSave(done))} onProblem={setProblem} />}
        onSave={() => doSave()}
        onDiscard={() => (dirty ? (setValues(base.values), clearErrors(), setAttempted(false)) : setAsk("discard"))}
        onPublish={() => setAsk("publish")}
        onHistory={() => setAsk("history")}
      />
      <AddSectionSheet
        page={kind}
        open={adding}
        onOpenChange={setAdding}
        sections={sections}
        onAdd={(type: SectionType) => {
          const s = blankSection(type);
          setSections([...sections, s]);
          setJustAdded(s.id);
          setAdding(false);
        }}
      />
      <PublishDialogs facts={facts} ask={ask} onClose={() => setAsk(null)} onJump={jumpToReadiness} onDone={showNotice} onRestored={() => showNotice("Restored into a draft. Review it, then publish.")} onStale={() => setStale(true)} />
      <ConfirmDialog open={stale} onOpenChange={(o) => !o && !reloading && setStale(false)} title="Someone else changed the site content" description="Reload to see their changes. That replaces what you typed. Choose Cancel to keep your text on the page so you can copy it first." confirmLabel="Reload" pendingLabel="Reloading" pending={reloading} onConfirm={() => void reload()} />
      <ConfirmDialog open={removing} onOpenChange={(o) => !o && !isPending && setRemoving(false)} title="Delete this page?" description="The page and its sections are removed from the draft. It leaves the store when you publish. You can bring it back from Version history." confirmLabel="Delete page" pendingLabel="Deleting" pending={isPending} onConfirm={removePage} destructive />
      <ConfirmDialog open={guard.leaving !== null} onOpenChange={(o) => !o && guard.stay()} title="Leave without saving?" description="You have changes that are not saved. If you leave now they are lost." confirmLabel="Leave" onConfirm={guard.leave} destructive />
    </>
  );
}
