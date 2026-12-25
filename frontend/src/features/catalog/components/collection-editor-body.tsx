"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, FileText, Image, Link2, MoreHorizontal, Search, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import { FormProvider, useForm, useWatch } from "react-hook-form";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { TitleIcon } from "@/components/shared/title-icon";
import { SearchPreview } from "@/components/shared/search-preview";
import { PublishStatus } from "@/components/shared/publish-status";
import { Button, buttonVariants } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { cn } from "@/lib/utils";
import { ArchivedBanner, ChangesBanner } from "@/features/publish/components/changes-banner";
import { PublishDialogs } from "@/features/publish/components/publish-dialogs";
import { PublishButton, PublishMenuItems } from "@/features/publish/components/publish-menu";
import type { Ask, PublishFacts } from "@/features/publish/lib/facts";
import type { ReadinessItem } from "@/features/publish/api/schemas";
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { ApiError, errorMessage } from "@/lib/api/client";
import { SEO_DESCRIPTION_MAX, SEO_TITLE_MAX, publicUrl, storeBase } from "@/lib/seo";

import { collectionKeys } from "../api/keys";
import { useDeleteCollection, useRestoreCollection, useUpdateCollection } from "../api/collection-hooks";
import { collectionSchema, type Collection } from "../api/collection-schemas";
import { COLLECTION_DESCRIPTION_MAX, COLLECTION_FIELDS, collectionDirty, collectionFormSchema, toCollectionForm, toCollectionPatch, type CollectionFormValues } from "../lib/collection-form";
import { mapApiError } from "../lib/form-errors";
import { slugify } from "../lib/slug";
import { useUnsavedGuard } from "../lib/unsaved-guard";
import { apiGet } from "@/lib/api/client";
import { SeoAiButton, SeoAiNote, useSeoAi } from "./seo-ai";
import { CollectionCover } from "./collection-cover";
import { CollectionProductsSection } from "./collection-products-section";
import { FieldGroup } from "./field-group";
import { TextAreaField, TextField } from "./form-fields";
import { RestoreDialog } from "./restore-dialog";
import { SaveBar } from "./save-bar";

function Box({ id, title, icon, description, action, children }: { id: string; title: string; icon: LucideIcon; description?: string; action?: React.ReactNode; children: React.ReactNode }) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="scroll-mt-32 border border-border bg-background">
      <header className="flex flex-wrap items-start justify-between gap-3 border-b border-border px-4 py-3 sm:px-5">
        <div className="min-w-0">
          <h2 id={`${id}-title`} tabIndex={-1} className="flex items-center gap-2 font-display text-lg leading-snug text-foreground outline-none">
            <TitleIcon icon={icon} />
            {title}
          </h2>
          {description ? <p className="mt-0.5 text-sm text-muted-foreground">{description}</p> : null}
        </div>
        {action ? <div className="shrink-0">{action}</div> : null}
      </header>
      <div className="p-4 sm:p-5">{children}</div>
    </section>
  );
}

/** Where each readiness code is fixed. Anything else is Basics. */
const CODE_BOX: Record<string, string> = { NO_COVER: "coll-cover", NO_COVER_IMAGE: "coll-cover", NO_PRODUCTS: "coll-products", NO_PRODUCT: "coll-products", NO_SEO_DESCRIPTION: "coll-seo", PRODUCTS_NOT_PUBLISHED: "coll-products" };

function jumpTo(item: ReadinessItem) {
  const id = CODE_BOX[item.code] ?? (item.section === "cover" ? "coll-cover" : item.section === "products" ? "coll-products" : item.section === "seo" ? "coll-seo" : "coll-basics");
  const el = document.getElementById(id);
  if (!el) return;
  el.scrollIntoView({ behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" });
  el.querySelector<HTMLElement>("h2")?.focus({ preventScroll: true });
}

function readOnlyReason(c: Collection, canManage: boolean): string | null {
  if (c.deleted_at) return "This collection is in the trash. Restore it to change it.";
  if (!canManage) return "Your role can look at collections but not change them.";
  if (c.status === "archived") return "This collection is archived. Unarchive it to edit.";
  if (!(c.can_edit ?? c.status !== "archived")) return "This collection cannot be changed right now.";
  return null;
}

/** The whole collection editor: name, address, description, cover, SEO with preview, and its products. */
export function CollectionEditorBody({ collection }: { collection: Collection }) {
  const { can } = useSession();
  const router = useRouter();
  const qc = useQueryClient();
  const reason = readOnlyReason(collection, can("catalog.manage"));
  const editable = reason === null;
  const saved = useMemo(() => toCollectionForm(collection), [collection]);
  const form = useForm<CollectionFormValues>({ resolver: zodResolver(collectionFormSchema), defaultValues: saved, mode: "onChange" });
  const now = useWatch({ control: form.control }) as CollectionFormValues;
  const dirty = editable && collectionDirty(now, saved);
  const guard = useUnsavedGuard(dirty);
  const update = useUpdateCollection(collection.id);
  const del = useDeleteCollection();
  const restore = useRestoreCollection();
  const [notice, showNotice] = useTransientMessage(4000);
  const [problem, setProblem] = useState<string | null>(null);
  const [stale, setStale] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [restoring, setRestoring] = useState(false);
  const [ask, setAsk] = useState<Ask | null>(null);

  const invalid = () => setProblem("Some fields need a look. They are marked below.");
  const save = form.handleSubmit((values) => {
    setProblem(null);
    const patch = toCollectionPatch(values, saved);
    if (Object.keys(patch).length === 0) return;
    update.mutate(
      { version: collection.version, ...patch },
      {
        onSuccess: (c) => {
          form.reset(toCollectionForm(c));
          showNotice("Saved");
        },
        onError: (e) => {
          if (e instanceof ApiError && e.code === "STALE_VERSION") {
            setStale(true);
            return;
          }
          const { fields, rest } = mapApiError(e, COLLECTION_FIELDS);
          fields.forEach((f, i) => form.setError(f.field as keyof CollectionFormValues, { message: f.message }, { shouldFocus: i === 0 }));
          if (rest) setProblem(rest);
          else invalid();
        },
      },
    );
  }, invalid);

  const reload = async () => {
    setReloading(true);
    try {
      const fresh = await qc.fetchQuery({ queryKey: collectionKeys.detail(collection.id), queryFn: ({ signal }) => apiGet(`/v1/collections/${encodeURIComponent(collection.id)}`, collectionSchema, signal), staleTime: 0 });
      form.reset(toCollectionForm(fresh));
    } catch (e) {
      setProblem(errorMessage(e));
    } finally {
      setReloading(false);
      setStale(false);
    }
  };

  const off = !editable || update.isPending;
  const ai = useSeoAi({ kind: "collections", id: collection.id }, off, {
    get: (box) => form.getValues(box),
    set: (box, value) => form.setValue(box, value, { shouldDirty: true }),
  });
  const indicator = !editable ? "" : update.isPending ? "Saving" : dirty ? "Unsaved changes" : (notice ?? "Saved");
  const base = storeBase();
  const deleted = !!collection.deleted_at;
  const facts: PublishFacts = { target: { kind: "collection", id: collection.id }, name: collection.name, status: collection.status, deleted, publishedVersion: collection.published_version, hasChanges: collection.has_unpublished_changes, version: collection.version, readiness: collection.readiness, dirty };

  return (
    <FormProvider {...form}>
      <div className="grid gap-1 border-b border-border pb-4">
        <Link href="/collections" className="inline-flex min-h-8 items-center gap-1 text-xs text-muted-foreground hover:text-foreground focus-visible:text-foreground">
          <ArrowLeft aria-hidden strokeWidth={1.5} className="size-3.5" />
          Collections
        </Link>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
            <h1 className="min-w-0 truncate font-display text-2xl text-foreground sm:text-3xl">{collection.name}</h1>
            <PublishStatus status={collection.status} hasChanges={collection.has_unpublished_changes} deleted={deleted} />
            <span role="status" aria-live="polite" className="text-xs text-muted-foreground">
              {indicator}
            </span>
          </div>
          <div className="flex items-center gap-2">
            <PublishButton facts={facts} onAsk={setAsk} />
            <DropdownMenu>
              <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label="More actions" className="size-11 shrink-0 md:size-9" />}>
                <MoreHorizontal aria-hidden strokeWidth={1.5} />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-52">
                <PublishMenuItems facts={facts} onAsk={setAsk} />
              </DropdownMenuContent>
            </DropdownMenu>
            {can("catalog.manage") && collection.status === "active" && !collection.deleted_at ? (
              // A private link to this collection, for a buyer or the press (Phase 17a).
              <Link href={`/share-links?new=collection&collection=${collection.id}`} className={cn(buttonVariants({ variant: "outline" }), "h-11 gap-2 px-4 sm:h-9")}>
                <Link2 aria-hidden strokeWidth={1.5} />
                Share
              </Link>
            ) : null}
            {can("catalog.manage") && !collection.deleted_at ? (
              <Button type="button" variant="destructive" className="h-11 px-4 sm:h-9" onClick={() => setDeleting(true)}>
                Delete
              </Button>
            ) : null}
          </div>
        </div>
      </div>

      <div className="mt-6 grid grid-cols-1 gap-6 pb-6">
        {collection.status === "archived" && !deleted ? <ArchivedBanner noun="collection" onUnarchive={() => setAsk("unarchive")} /> : null}
        {collection.has_unpublished_changes && collection.status === "active" ? <ChangesBanner onView={() => setAsk("changes")} onDiscard={() => setAsk("discard")} /> : null}
        {reason && collection.status !== "archived" ? (
          <div role="status" className="flex flex-wrap items-center justify-between gap-3 border border-border bg-surface px-4 py-3 text-sm text-foreground">
            <span>{reason}</span>
            {collection.deleted_at && can("catalog.manage") ? (
              <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => setRestoring(true)}>
                Restore
              </Button>
            ) : null}
          </div>
        ) : null}
        <Box id="coll-basics" title="Basics" icon={FileText} description="What the collection is called and where it lives on the store.">
          <FieldGroup disabled={off}>
            <TextField<CollectionFormValues> name="name" label="Name" />
            <div className="grid gap-2">
              <div className="flex items-end gap-2">
                <TextField<CollectionFormValues> name="slug" label="Web address" className="min-w-0 flex-1" />
                <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" onClick={() => form.setValue("slug", slugify(form.getValues("name")), { shouldDirty: true, shouldValidate: true })}>
                  Make from name
                </Button>
              </div>
              <p className="text-xs break-all text-muted-foreground">{publicUrl(base, "collections", now.slug || "web-address")}</p>
              {collection.first_published_at && now.slug !== collection.slug ? <p className="text-xs text-foreground">Changing this keeps the old link working by redirecting it.</p> : null}
            </div>
            <TextAreaField<CollectionFormValues> name="description" label="Description" counter={COLLECTION_DESCRIPTION_MAX} rows={4} aiField="catalog.description" />
          </FieldGroup>
        </Box>
        <Box id="coll-cover" title="Cover" icon={Image} description="The picture that stands for this collection. It saves straight away.">
          <CollectionCover collection={collection} disabled={!editable} />
        </Box>
        <Box id="coll-seo" title="SEO" icon={Search} description="How this collection looks in search results." action={<SeoAiButton ai={ai} />}>
          <div className="grid grid-cols-1 gap-5">
            <SeoAiNote ai={ai} />
            <FieldGroup disabled={off || ai.pending}>
              <TextField<CollectionFormValues> name="seo_title" label="SEO title" counter={SEO_TITLE_MAX} />
              <TextAreaField<CollectionFormValues> name="seo_description" label="SEO description" counter={SEO_DESCRIPTION_MAX} rows={3} />
            </FieldGroup>
            <SearchPreview seoTitle={now.seo_title} seoDescription={now.seo_description} name={now.name} description={now.description} slug={now.slug} section="collections" />
          </div>
        </Box>
        <CollectionProductsSection collection={collection} disabled={!editable} />
      </div>
      {editable ? <SaveBar dirty={dirty} saving={update.isPending} problem={problem} onSave={() => void save()} onDiscard={() => { form.reset(saved); setProblem(null); }} leaving={guard.leaving} onStay={guard.stay} onLeave={guard.leave} /> : problem ? <p role="alert" className="text-sm text-danger">{problem}</p> : null}

      <ConfirmDialog open={stale} onOpenChange={(o) => !o && !reloading && setStale(false)} title="Someone else changed this collection" description="Reload to see their changes. That replaces what you typed. Choose Cancel to keep your text on the page so you can copy it first." confirmLabel="Reload" pendingLabel="Reloading" pending={reloading} onConfirm={() => void reload()} />
      <ConfirmDialog
        open={deleting}
        onOpenChange={(o) => {
          setDeleting(o);
          if (!o) setDeleteError(null);
        }}
        title={`Delete ${collection.name}?`}
        description="It moves to the Trash and you can restore it. The products in it are not deleted."
        confirmLabel="Delete"
        pendingLabel="Deleting"
        pending={del.isPending}
        error={deleteError}
        destructive
        onConfirm={() => del.mutate(collection.id, { onSuccess: () => { setDeleting(false); router.push("/collections"); }, onError: (e) => setDeleteError(errorMessage(e)) })}
      />
      <PublishDialogs
        facts={facts}
        ask={ask}
        onClose={() => setAsk(null)}
        onJump={jumpTo}
        onDone={showNotice}
        onRestored={(r) => {
          void reload();
          showNotice(r.skipped.length ? `Restored, ${r.skipped.length} skipped. Review, then publish.` : "Restored. Review, then publish.");
        }}
        onStale={() => setStale(true)}
      />
      <RestoreDialog target={restoring ? { id: collection.id, name: collection.name } : null} noun="collection" run={(id, slug) => restore.mutateAsync({ id, slug })} onClose={() => setRestoring(false)} onRestored={() => showNotice("Restored as a draft")} />
    </FormProvider>
  );
}
