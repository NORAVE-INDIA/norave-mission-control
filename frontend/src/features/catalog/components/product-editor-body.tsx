"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { motion, useReducedMotion } from "motion/react";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { FormProvider, useForm, useWatch } from "react-hook-form";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { ProductBatchesSection } from "@/features/batches/components/product-batches-section";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { duration, ease } from "@/lib/motion";
import { ApiError, errorMessage } from "@/lib/api/client";

import { ArchivedBanner, ChangesBanner } from "@/features/publish/components/changes-banner";
import { PublishDialogs } from "@/features/publish/components/publish-dialogs";
import { PublishButton, PublishMenuItems } from "@/features/publish/components/publish-menu";
import type { Ask, PublishFacts } from "@/features/publish/lib/facts";
import { PublishStatus } from "@/components/shared/publish-status";

import { reloadProduct, useDuplicateProduct, useRestoreProduct, useUpdateProduct } from "../api/hooks";
import type { Product } from "../api/schemas";
import { mapApiError } from "../lib/form-errors";
import { FIELD_KEYS, formKeyOf, isDirty, toFormValues, toPatch, type FieldKey, type ProductFormValues } from "../lib/product-form";
import { productFormSchema } from "../lib/product-form-schema";
import { useUnsavedGuard } from "../lib/unsaved-guard";
import { jumpToItem, jumpToSection, useActiveSection } from "../lib/use-active-section";
import { sectionsFor } from "../lib/readiness";
import { AmazonSection } from "./amazon-section";
import { BasicsSection } from "./basics-section";
import { EditorHeader } from "./editor-header";
import { ImagesSection } from "./images-section";
import { LegalSection } from "./legal-section";
import { ProductLooksSection } from "./product-looks-section";
import { CostsSection } from "./costs-section";
import { PricesSection } from "./prices-section";
import { ProductGlance } from "./product-glance";
import { DeleteProductDialog } from "./product-actions";
import { ReadinessPanel } from "./readiness-panel";
import { RestoreDialog } from "./restore-dialog";
import { SaveBar } from "./save-bar";
import { GroupHeading, SectionRail } from "./section-nav";
import { WhereItShows } from "./where-it-shows";
import { FitSection } from "./fit-section";
import { WearWithSection } from "./wear-with-section";
import { SeoSection } from "./seo-section";
import { StorySection } from "./story-section";
import { StarButton } from "./star-button";
import { StockSection } from "./stock-section";
import { VariantsSection } from "./variants-section";
import { NewsPart } from "@/features/news/components/news-bits";
import { ReviewsLink } from "@/features/reviews/components/reviews-link";

/** Why the fields are switched off, in a sentence. null when the person can edit. */
export function readOnlyReason(product: Product, canManage: boolean): string | null {
  if (product.deleted_at) return "This product is in the trash. Restore it to change it.";
  if (!canManage) return "Your role can look at products but not change them.";
  if (product.status === "archived") return "This product is archived. Unarchive it to edit.";
  if (!product.can_edit) return "This product cannot be changed right now.";
  return null;
}

/** The whole editor for one loaded product: header, readiness, sections, the Save bar and the questions it may ask. */
export function ProductEditorBody({ product }: { product: Product }) {
  // The version the form was loaded or last saved from. A background refresh never moves it, so a save
  // always says which version the person was looking at and another person's change is never overwritten.
  const [base, setBase] = useState(product);
  const { can } = useSession();
  const router = useRouter();
  const qc = useQueryClient();
  const reason = readOnlyReason(product, can("catalog.manage"));
  const editable = reason === null;
  const saved = useMemo(() => toFormValues(base), [base]);
  const schema = useMemo(() => productFormSchema(), []);
  const form = useForm<ProductFormValues>({ resolver: zodResolver(schema), defaultValues: saved, mode: "onChange" });
  const now = useWatch({ control: form.control }) as ProductFormValues;
  const dirty = editable && isDirty(now, saved);
  const guard = useUnsavedGuard(dirty);
  const changedUnderneath = product.version !== base.version;
  // Nothing typed yet, so the newer version can simply be shown.
  useEffect(() => {
    if (!changedUnderneath || dirty) return;
    // Syncing to a newer server version while the form is untouched, so there is nothing of the person's to lose.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setBase(product);
    form.reset(toFormValues(product));
  }, [changedUnderneath, dirty, product, form]);
  const active = useActiveSection();
  const sections = useMemo(() => sectionsFor(can), [can]);
  // A link to a part of the product (/products/x#costs from Margin, #variants from Barcodes) opens at that part once
  // the sections are drawn; the browser cannot, as they are drawn after it looks.
  useEffect(() => {
    const id = window.location.hash.slice(1);
    const part = sections.find((s) => s.id === id);
    if (!part) return;
    const frame = requestAnimationFrame(() => jumpToSection(part.id));
    return () => cancelAnimationFrame(frame);
    // Once, when the product first opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const update = useUpdateProduct(product.id);
  const duplicate = useDuplicateProduct();
  const restore = useRestoreProduct();
  const [notice, showNotice] = useTransientMessage(4000);
  const [problem, setProblem] = useState<string | null>(null);
  const [stale, setStale] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [restoring, setRestoring] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [copying, setCopying] = useState(false);
  const [ask, setAsk] = useState<Ask | null>(null);
  const reduce = useReducedMotion();

  const invalid = () => setProblem("Some fields need a look. They are marked below.");
  const save = form.handleSubmit((values) => {
    setProblem(null);
    const patch = toPatch(values, saved);
    if (Object.keys(patch).length === 0) return;
    update.mutate(
      { version: base.version, ...patch },
      {
        onSuccess: (p) => {
          setBase(p);
          form.reset(toFormValues(p));
          showNotice("Saved");
        },
        onError: (e) => {
          if (e instanceof ApiError && e.code === "STALE_VERSION") {
            setStale(true);
            return;
          }
          const { fields, rest } = mapApiError(e, FIELD_KEYS, formKeyOf);
          fields.forEach((f, i) => form.setError(f.field as FieldKey, { message: f.message }, { shouldFocus: i === 0 }));
          if (rest) setProblem(rest);
          else invalid();
        },
      },
    );
  }, invalid);

  const reload = async () => {
    setReloading(true);
    try {
      const fresh = await reloadProduct(qc, product.id);
      setBase(fresh);
      form.reset(toFormValues(fresh));
      setStale(false);
    } catch (e) {
      setProblem(errorMessage(e));
      setStale(false);
    } finally {
      setReloading(false);
    }
  };

  const copy = () =>
    duplicate.mutate(product.id, {
      onSuccess: (p) => router.push(`/products/${p.id}`),
      onError: (e) => setProblem(`The copy was not made. ${errorMessage(e)}`),
    });
  const showChanged = changedUnderneath && dirty && !update.isPending;
  const indicator = update.isPending ? "Saving" : dirty ? "Unsaved changes" : (notice ?? "Saved");
  const sectionsOff = !editable || update.isPending;
  const deleted = !!product.deleted_at;
  const facts: PublishFacts = { target: { kind: "product", id: product.id }, name: product.name, status: product.status, deleted, publishedVersion: product.published_version, hasChanges: product.has_unpublished_changes, version: product.version, readiness: product.readiness, dirty };

  return (
    <FormProvider {...form}>
      <EditorHeader
        name={product.name}
        inTrash={deleted}
        statusBadge={<PublishStatus status={product.status} hasChanges={product.has_unpublished_changes} deleted={deleted} />}
        publishButton={<PublishButton facts={facts} onAsk={setAsk} />}
        publishItems={<PublishMenuItems facts={facts} onAsk={setAsk} />}
        star={deleted ? undefined : <StarButton variant="label" id={product.id} name={product.name} madeFor={product.made_for} onNotice={showNotice} />}
        indicator={editable ? indicator : ""}
        canManage={can("catalog.manage")}
        active={active}
        sections={sections}
        onDuplicate={() => (dirty ? setCopying(true) : copy())}
        onDelete={() => setDeleting(true)}
      />
      <div className="mt-4 grid gap-4">
        <ProductGlance
          product={product}
          canPrice={can("price.change") && editable}
          canStock={can("stock.adjust")}
          sellState={now.sell_state}
          onSellState={editable ? (v) => !update.isPending && form.setValue("sell_state", v, { shouldDirty: true }) : undefined}
        />
        <NewsPart row={product.id} part="categories">
          <WhereItShows product={product} madeFor={now.made_for} dirty={dirty} onMadeFor={editable ? (v) => !update.isPending && form.setValue("made_for", v, { shouldDirty: true }) : undefined} />
        </NewsPart>
        {reason && product.status !== "archived" ? (
          <div role="status" className="flex flex-wrap items-center justify-between gap-3 border border-border bg-surface px-4 py-3 text-sm text-foreground">
            <span>{reason}</span>
            {product.deleted_at && can("catalog.manage") ? (
              <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => setRestoring(true)}>
                Restore
              </Button>
            ) : null}
          </div>
        ) : null}
        {product.status === "archived" && !deleted ? <ArchivedBanner noun="product" onUnarchive={() => setAsk("unarchive")} /> : null}
        {product.has_unpublished_changes && product.status === "active" ? <ChangesBanner onView={() => setAsk("changes")} onDiscard={() => setAsk("discard")} /> : null}
        {showChanged ? (
          <div role="status" className="flex flex-wrap items-center justify-between gap-3 border border-border bg-surface px-4 py-3 text-sm text-foreground">
            <span>Someone else changed this product. Reload to see their changes.</span>
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={reloading} onClick={() => void reload()}>
              {reloading ? "Reloading" : "Reload"}
            </Button>
          </div>
        ) : null}
        <ReadinessPanel items={product.readiness} />
      </div>
      {/* The page arrives softly in place of its skeleton. Opacity only, so the sticky list and the anchors stay put. */}
      <motion.div initial={reduce ? false : { opacity: 0 }} animate={{ opacity: 1 }} transition={{ duration: duration.base, ease }} className="mt-6 lg:grid lg:grid-cols-[11rem_minmax(0,1fr)] lg:gap-8">
        <SectionRail active={active} sections={sections} />
        <div className="grid min-w-0 grid-cols-1 gap-6 pb-6">
          {/* Same order as SECTIONS: each heading, then its sections. */}
          <GroupHeading group="essentials" sections={sections} />
          <BasicsSection product={product} disabled={sectionsOff} />
          <ImagesSection product={product} disabled={!editable} />
          <NewsPart row={product.id} part="sizes">
            <VariantsSection product={product} disabled={!editable} />
          </NewsPart>
          <PricesSection product={product} canPrice={can("price.change")} editable={editable} />
          {can("costs.view") ? <CostsSection product={product} /> : null}
          <GroupHeading group="stock" sections={sections} />
          <StockSection product={product} canAdjust={can("stock.adjust")} />
          <ProductBatchesSection productId={product.id} productName={product.name} live={product.status === "active"} deleted={!!product.deleted_at} />
          <GroupHeading group="shopper" sections={sections} />
          <ProductLooksSection productId={product.id} disabled={!editable} />
          <ReviewsLink of="product" id={product.id} className="border border-border p-4 sm:px-5" />
          <StorySection product={product} disabled={sectionsOff} />
          <FitSection disabled={sectionsOff} />
          <WearWithSection product={product} disabled={sectionsOff} />
          <SeoSection productId={product.id} disabled={sectionsOff} />
          <GroupHeading group="legal" sections={sections} />
          <LegalSection product={product} disabled={sectionsOff} />
          <GroupHeading group="amazon" sections={sections} />
          <AmazonSection productId={product.id} disabled={sectionsOff} />
        </div>
      </motion.div>
      {editable ? <SaveBar dirty={dirty} saving={update.isPending} problem={problem} onSave={() => void save()} onDiscard={() => { form.reset(saved); setProblem(null); }} leaving={guard.leaving} onStay={guard.stay} onLeave={guard.leave} /> : problem ? <p role="alert" className="text-sm text-danger">{problem}</p> : null}

      <ConfirmDialog open={stale} onOpenChange={(o) => !o && !reloading && setStale(false)} title="Someone else changed this product" description="Reload to see their changes. That replaces what you typed. Choose Cancel to keep your text on the page so you can copy it first." confirmLabel="Reload" pendingLabel="Reloading" pending={reloading} onConfirm={() => void reload()} />
      <ConfirmDialog open={copying} onOpenChange={setCopying} title="Make a copy?" description="You have unsaved changes. The copy is made from the saved product, so those changes are left out of it and stay here." confirmLabel="Make copy" pendingLabel="Copying" pending={duplicate.isPending} onConfirm={() => { setCopying(false); copy(); }} />
      <PublishDialogs
        facts={facts}
        ask={ask}
        onClose={() => setAsk(null)}
        onJump={jumpToItem}
        onDone={showNotice}
        onRestored={(r) => {
          void reload();
          showNotice(r.skipped.length ? `Restored, ${r.skipped.length} skipped. Review, then publish.` : "Restored. Review, then publish.");
        }}
        onStale={() => setStale(true)}
      />
      <DeleteProductDialog product={product} open={deleting} onOpenChange={setDeleting} />
      <RestoreDialog target={restoring ? { id: product.id, name: product.name } : null} noun="product" run={(id, slug) => restore.mutateAsync({ id, slug })} onClose={() => setRestoring(false)} onRestored={() => showNotice("Restored as a draft")} />
    </FormProvider>
  );
}
