"use client";

import { Aperture, ImagePlus, Link2 } from "lucide-react";
import Link from "next/link";
import { AnimatePresence, motion } from "motion/react";
import { useRouter, useSearchParams } from "next/navigation";
import { memo, useCallback, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { MediaPicker } from "@/components/shared/media-picker";
import { PageHeader } from "@/components/shared/page-header";
import { SideTabs, type Side } from "@/components/shared/side-tabs";
import { SortableList } from "@/components/shared/sortable-list";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { useSession } from "@/features/auth/components/session-provider";
import { WomensSideNote } from "@/features/site/components/womens-side-note";
import { ApiError, errorMessage } from "@/lib/api/client";
import { duration, ease, easeInOut } from "@/lib/motion";
import { cn } from "@/lib/utils";

import {
  useCreateLook,
  useLooks,
  useReorderLooks,
  useUpdateLook,
  type Look,
} from "../api/looks";
import { FITTABLE_CODES } from "../lib/look-fit";
import { withShownOrder } from "../lib/shown-order";
import { LookFitDialog } from "./look-fit-dialog";

const BUTTON = "h-11 px-4 sm:h-9";
const HREFS = { men: "/looks", women: "/looks?side=women" };
/** What each side's Lookbook is made of. */
const ABOUT = {
  men: {
    text: "Whole photos of the pieces worn in a real place, or a model cut out on a see-through background. Tag each product on the photo, give it a title and one line, and add closer photos of the pieces. Looks show in the men's Lookbook, on any page with a Lookbook section and on the page of every tagged product.",
    empty: "Add a photo of the pieces worn in a real place, then tag them on it.",
    list: "Men's looks, in order",
  },
  women: {
    text: "Whole photos of the pieces worn in a real place. Tag each product on the photo, give it a title and one line, and add closer photos of the pieces. Looks show in the women's Lookbook, on her front page and on the page of every tagged product.",
    empty: "Add a photo of the pieces worn in a real place, then tag them on it.",
    list: "Women's looks, in order",
  },
} as const;

/** Loading look of the Lookbook screen: rows with a photo, a title and a switch, of varied widths. */
export function LooksSkeleton() {
  return (
    <div
      aria-busy
      aria-label="Loading the lookbook"
      className="divide-y divide-border border border-border"
    >
      {Array.from({ length: 5 }, (_, i) => (
        <div key={i} className="flex items-center gap-3 px-3 py-2 sm:px-4">
          <Skeleton className="h-16 w-12 shrink-0" />
          <div className="flex min-w-0 flex-1 flex-col gap-2">
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
            <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
          </div>
          <Skeleton className="h-6 w-11 shrink-0" />
        </div>
      ))}
    </div>
  );
}

function pieceText(n: number): string {
  return n === 0
    ? "No products tagged"
    : n === 1
      ? "1 product tagged"
      : `${n} products tagged`;
}

type RowProps = {
  look: Look;
  canEdit: boolean;
  onProblem: (m: string | null) => void;
};

const LookRow = memo(function LookRow({ look, canEdit, onProblem }: RowProps) {
  const update = useUpdateLook(look.id);
  const blocked = !look.visible && !look.can_show;
  return (
    <div className="flex min-w-0 items-center gap-3">
      <Link
        href={`/looks/${look.id}`}
        className="flex min-w-0 flex-1 items-center gap-3 outline-none focus-visible:underline"
      >
        <div className="h-16 w-12 shrink-0 overflow-hidden bg-surface-strong ring-1 ring-border">
          {look.thumb_url ? (
            // Served from the media bucket, already resized.
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={look.thumb_url}
              alt=""
              width={320}
              height={320}
              loading="lazy"
              decoding="async"
              className="size-full object-cover"
              style={{ objectPosition: `${look.focus_x}% ${look.focus_y}%` }} // the look's own focus point
            />
          ) : null}
        </div>
        <span className="min-w-0">
          <span className="line-clamp-2 text-sm font-medium text-foreground">
            {look.title || "Untitled look"}
          </span>
          <span className="block text-xs text-muted-foreground">
            {pieceText(look.piece_count)}
          </span>
        </span>
      </Link>
      {look.side === "both" ? <Badge variant="outline">Both sides</Badge> : null}
      {look.visible && !look.on_store ? (
        <Badge variant="outline">Hidden by the store</Badge>
      ) : null}
      <Switch
        checked={look.visible}
        disabled={!canEdit || update.isPending || blocked}
        aria-label={`Show ${look.title || "this look"} on the store`}
        title={blocked ? look.reason : undefined}
        onCheckedChange={(visible) => {
          onProblem(null);
          update.mutate(
            { visible },
            {
              onError: (e) =>
                onProblem(`That did not save. ${errorMessage(e)}`),
            },
          );
        }}
      />
    </div>
  );
});

/** The Lookbook screen: one side's looks in order (?side=women), each with its switch. A look is a photo tagged with products. */
export function LooksView() {
  const side: Side = useSearchParams().get("side") === "women" ? "women" : "men";
  const about = ABOUT[side];
  const router = useRouter();
  const { can } = useSession();
  const canEdit = can("content.edit");
  const looks = useLooks();
  const create = useCreateLook();
  const reorder = useReorderLooks();
  const [picking, setPicking] = useState(false);
  // A problem belongs to the Lookbook it happened on, so it goes when the other side opens.
  const [failed, setFailed] = useState<{ side: Side; text: string } | null>(null);
  const setProblem = useCallback((text: string | null) => setFailed(text === null ? null : { side, text }), [side]);
  const problem = failed?.side === side ? failed.text : null;

  const onReorder = (ids: string[]) => {
    setProblem(null);
    // One order holds the looks of both sides, so the other side's keep their places.
    reorder.mutate(withShownOrder((looks.data?.looks ?? []).map((l) => l.id), ids), {
      onError: (e) =>
        setProblem(
          e instanceof ApiError && e.code === "STALE_ORDER"
            ? e.message
            : `The order was not saved. ${errorMessage(e)}`,
        ),
    });
  };
  const [fitting, setFitting] = useState<{ id: string; reason: string } | null>(
    null,
  );
  const onPick = useCallback(
    (ids: string[]) => {
      setProblem(null);
      const id = ids[0];
      const onSuccess = (look: Look) => router.push(`/looks/${look.id}`);
      const refused = (e: Error) => setProblem(`The look was not added. ${errorMessage(e)}`);
      const addScene = () => create.mutate({ asset_id: id, side, kind: "scene" }, { onSuccess, onError: refused });
      if (side === "women") return addScene();
      create.mutate(
        { asset_id: id },
        {
          onSuccess,
          onError: (e) => {
            const code = e instanceof ApiError ? e.code : "";
            // His Lookbook takes both: a photo with its background is a whole photo, a cut-out off the look frame is placed on it.
            if (code === "LOOK_PHOTO_NOT_CUT_OUT") addScene();
            else if (FITTABLE_CODES.has(code)) setFitting({ id, reason: (e as Error).message });
            else refused(e);
          },
        },
      );
    },
    [create, router, side, setProblem],
  );

  const data = looks.data;
  const full = data ? data.looks.length >= data.max : false;
  const shown = data?.looks.filter((l) => l.side === side || l.side === "both") ?? [];
  return (
    <>
      <PageHeader
        title="Lookbook"
        description={about.text}
        action={
          <div className="flex flex-wrap items-center gap-2">
            {side === "men" && can("catalog.manage") ? (
              // A private link to the lookbook, for a buyer or the press (Phase 17a).
              <Link href="/share-links?new=lookbook" className={cn(buttonVariants({ variant: "outline" }), BUTTON, "gap-2")}>
                <Link2 aria-hidden strokeWidth={1.5} />
                Share
              </Link>
            ) : null}
            {canEdit ? (
              <Button type="button" className={BUTTON} disabled={full || create.isPending} onClick={() => setPicking(true)}>
                <ImagePlus aria-hidden strokeWidth={1.5} />
                Add a look
              </Button>
            ) : null}
          </div>
        }
      />
      <SideTabs label="Whose Lookbook" side={side} hrefs={HREFS} className="mb-6" />
      <p
        role="status"
        aria-live="polite"
        className={
          problem
            ? "mb-4 border border-danger px-4 py-3 text-sm text-danger"
            : "sr-only"
        }
      >
        {problem}
      </p>
      <AnimatePresence mode="wait" initial={false}>
        <motion.div key={side} initial={{ opacity: 0 }} animate={{ opacity: 1, transition: { duration: duration.menu, ease } }} exit={{ opacity: 0, transition: { duration: duration.fast / 2, ease: easeInOut } }} className="flex flex-col gap-4">
          {side === "women" ? <WomensSideNote path="/women/lookbook" /> : null}
          {canEdit ? null : <p className="text-sm text-muted-foreground">Only owners, admins and editors change the looks.</p>}
          {looks.isPending ? (
            <LooksSkeleton />
          ) : !data ? (
            <div className="border border-border">
              <EmptyState
                icon={Aperture}
                title="The lookbook did not load"
                text={errorMessage(looks.error)}
                action={
                  <Button variant="outline" className={BUTTON} onClick={() => void looks.refetch()}>
                    Try again
                  </Button>
                }
              />
            </div>
          ) : shown.length === 0 ? (
            <div className="border border-border">
              <EmptyState
                icon={Aperture}
                title="No looks yet"
                text={about.empty}
                action={
                  canEdit ? (
                    <Button className={BUTTON} disabled={full} onClick={() => setPicking(true)}>
                      Add a look
                    </Button>
                  ) : undefined
                }
              />
            </div>
          ) : (
            <section aria-label="Looks" className="flex flex-col gap-3">
              <p className="text-xs text-muted-foreground tabular-nums">{`${shown.length} ${shown.length === 1 ? "look" : "looks"}, shown on the store in this order. ${data.looks.length} of ${data.max} across both sides.`}</p>
              <SortableList
                items={shown}
                getId={(l) => l.id}
                getLabel={(l) => l.title || "Untitled look"}
                label={about.list}
                layout="stacked"
                draggable
                pending={reorder.isPending}
                readOnly={!canEdit}
                onReorder={onReorder}
                renderItem={(l) => <LookRow look={l} canEdit={canEdit} onProblem={setProblem} />}
              />
            </section>
          )}
        </motion.div>
      </AnimatePresence>
      <MediaPicker
        open={picking}
        onOpenChange={setPicking}
        title="Add a look"
        confirmLabel="Add look"
        onPick={onPick}
      />
      <LookFitDialog
        assetId={fitting?.id ?? null}
        reason={fitting?.reason ?? ""}
        onClose={() => setFitting(null)}
        onAdded={(look) => {
          // Close at once so the dialog cannot be used again while the look's page opens.
          setFitting(null);
          router.push(`/looks/${look.id}`);
        }}
      />
    </>
  );
}
