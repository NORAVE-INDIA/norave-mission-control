"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Star } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import Link from "next/link";
import { useMemo, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Reveal } from "@/components/shared/reveal";
import { Skeleton } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useLinkTargets, useSaveDraft, useSite } from "@/features/site/api/hooks";
import { siteKeys } from "@/features/site/api/keys";
import { mainCardOf, mainCardPlan, toPagesBody, toPagesForm } from "@/features/pages/lib/pages-form";
import { ApiError, errorMessage } from "@/lib/api/client";
import { duration, ease, easeInOut } from "@/lib/motion";

import type { Product } from "../api/schemas";

const swap = { initial: { opacity: 0 }, animate: { opacity: 1, transition: { duration: duration.fast, ease } }, exit: { opacity: 0, transition: { duration: duration.fast * 0.6, ease: easeInOut } } };

/**
 * The home page's main card (its first featured section) from the product: whether this piece is it, and a button
 * that makes it so after a confirm naming the piece it replaces. It saves into the site's draft like Pages does, so
 * it goes live when the site is published, and a piece not on the store is never offered (publishing refuses it).
 */
export function MainCard({ product }: { product: Product }) {
  const { can } = useSession();
  const qc = useQueryClient();
  const site = useSite();
  const links = useLinkTargets(true);
  const save = useSaveDraft();
  const [asking, setAsking] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [done, setDone] = useState(false);

  const current = useMemo(() => (site.data ? mainCardOf(toPagesForm(site.data).home) : ""), [site.data]);
  const plan = useMemo(() => (site.data ? mainCardPlan(site.data, product.slug) : null), [site.data, product.slug]);
  const nameOf = (slug: string) => links.data?.items.find((t) => t.href === `/products/${slug}`)?.label ?? "a piece no longer on the store";
  const onStore = links.data?.items.some((t) => t.href === `/products/${product.slug}`) ?? false;
  const isMain = current === product.slug;
  const canEdit = can("content.edit") && site.data?.can_edit !== false && !product.deleted_at;

  const confirm = () => {
    if (!site.data || !plan || plan.refused) return;
    setProblem(null);
    save.mutate(
      { revision: site.data.draft_revision ?? null, pages: toPagesBody(plan.values) },
      {
        onSuccess: () => {
          setAsking(false);
          setDone(true);
        },
        onError: (e) => {
          setAsking(false);
          // A refused field is another section of the home page, which only Pages can show.
          setProblem(`The main card did not change. ${e instanceof ApiError && e.fields ? "A section of the home page needs fixing first. Open Pages, then Home page, to see it." : errorMessage(e)}`);
          // Someone else may have saved the site meanwhile; read it again so the next try uses their version.
          void qc.invalidateQueries({ queryKey: siteKeys.doc() });
        },
      },
    );
  };

  const description = !plan
    ? ""
    : plan.how === "swap"
      ? `It takes the place of ${nameOf(plan.replaced)} on the home page.`
      : plan.how === "show"
        ? "The main card is switched off on the home page now. This switches it back on, showing this piece."
        : "The home page has no main card yet. This adds one under the opening words, showing this piece.";

  const state = site.isPending || links.isPending ? "loading" : site.isError || links.isError ? "error" : isMain ? "main" : !onStore ? "off" : canEdit ? "can" : "no";

  return (
    <div className="grid gap-2 border-t border-border pt-3">
      <AnimatePresence mode="wait" initial={false}>
        {state === "loading" ? (
          <motion.div key="loading" {...swap} aria-busy aria-label="Loading the home page">
            <Skeleton className="h-9 w-48" />
          </motion.div>
        ) : state === "error" ? (
          <motion.p key="error" {...swap} role="alert" className="text-sm text-danger">
            The home page did not load. {errorMessage(site.error ?? links.error)}
          </motion.p>
        ) : state === "main" ? (
          <motion.p key="main" {...swap} className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-foreground">
            <Star aria-hidden strokeWidth={1.5} className="size-4 fill-current" />
            The main card on the home page.
            <Link href="/pages/home" className="inline-flex min-h-11 items-center text-xs text-muted-foreground underline-offset-4 outline-none hover:text-foreground hover:underline focus-visible:underline">
              {site.data?.has_unpublished_changes ? "Open the home page to publish" : "Open the home page"}
            </Link>
          </motion.p>
        ) : state === "can" ? (
          <motion.div key="can" {...swap}>
            <button
              type="button"
              disabled={save.isPending}
              onClick={() => {
                setProblem(null);
                setAsking(true);
              }}
              className="inline-flex min-h-11 items-center gap-1.5 border border-border px-3 text-sm text-foreground outline-none transition-[border-color,transform] duration-150 ease-out hover:border-border-strong focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 sm:min-h-9"
            >
              <Star aria-hidden strokeWidth={1.5} className="size-3.5" />
              Make it the main card
            </button>
          </motion.div>
        ) : (
          <motion.p key={state} {...swap} className="text-xs text-muted-foreground">
            {state === "off" ? "Once it is on the store, it can be the main card on the home page." : "Only owners, admins and editors choose the main card on the home page."}
          </motion.p>
        )}
      </AnimatePresence>
      <Reveal show={done && isMain && !!site.data?.has_unpublished_changes}>
        <p role="status" className="text-xs text-muted-foreground">
          Saved in the site&apos;s draft. Shoppers see it once the site is published.
        </p>
      </Reveal>
      <Reveal show={!!problem}>
        <p role="alert" className="text-xs text-danger">
          {problem}
        </p>
      </Reveal>
      <ConfirmDialog
        open={asking}
        onOpenChange={(o) => !save.isPending && setAsking(o)}
        title={`Make ${product.name} the main card?`}
        description={plan?.refused ?? `${description} The change waits in the site's draft until the site is published.`}
        confirmLabel="Make it the main card"
        pendingLabel="Saving"
        pending={save.isPending}
        submitDisabled={!plan || !!plan.refused || plan.how === "same"}
        onConfirm={confirm}
      />
    </div>
  );
}
