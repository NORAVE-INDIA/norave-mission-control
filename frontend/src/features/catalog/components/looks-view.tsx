"use client";

import { Aperture, ImagePlus, Link2 } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { memo, useCallback, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { MediaPicker } from "@/components/shared/media-picker";
import { PageHeader } from "@/components/shared/page-header";
import { SortableList } from "@/components/shared/sortable-list";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import {
  useCreateLook,
  useLooks,
  useReorderLooks,
  useUpdateLook,
  type Look,
} from "../api/looks";
import { FITTABLE_CODES } from "../lib/look-fit";
import { LookFitDialog } from "./look-fit-dialog";

const BUTTON = "h-11 px-4 sm:h-9";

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
            />
          ) : null}
        </div>
        <span className="min-w-0">
          <span className="block truncate text-sm font-medium text-foreground">
            {look.title || "Untitled look"}
          </span>
          <span className="block truncate text-xs text-muted-foreground">
            {pieceText(look.piece_count)}
          </span>
        </span>
      </Link>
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

/** The Lookbook screen: every look in runway order, with its switch. A look is a photo tagged with products. */
export function LooksView() {
  const router = useRouter();
  const { can } = useSession();
  const canEdit = can("content.edit");
  const looks = useLooks();
  const create = useCreateLook();
  const reorder = useReorderLooks();
  const [picking, setPicking] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);

  const onReorder = (ids: string[]) => {
    setProblem(null);
    reorder.mutate(ids, {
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
      create.mutate(
        { asset_id: id },
        {
          onSuccess: (look) => router.push(`/looks/${look.id}`),
          // A cut-out that is off the look frame is placed on it, never refused.
          onError: (e) =>
            e instanceof ApiError && FITTABLE_CODES.has(e.code)
              ? setFitting({ id, reason: e.message })
              : setProblem(`The look was not added. ${errorMessage(e)}`),
        },
      );
    },
    [create, router],
  );

  const data = looks.data;
  const full = data ? data.looks.length >= data.max : false;
  return (
    <>
      <PageHeader
        title="Lookbook"
        description="Photos of the pieces worn together: the model cut out on a see-through background, full length, in a tall portrait. Tag each product on the photo and shoppers can tap a pin to open it. Looks show on any page with a Lookbook section and on the page of every tagged product."
        action={
          <div className="flex flex-wrap items-center gap-2">
            {can("catalog.manage") ? (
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
      {looks.isPending ? (
        <LooksSkeleton />
      ) : !data ? (
        <div className="border border-border">
          <EmptyState
            icon={Aperture}
            title="The lookbook did not load"
            text={errorMessage(looks.error)}
            action={
              <Button
                variant="outline"
                className={BUTTON}
                onClick={() => void looks.refetch()}
              >
                Try again
              </Button>
            }
          />
        </div>
      ) : data.looks.length === 0 ? (
        <div className="border border-border">
          <EmptyState
            icon={Aperture}
            title="No looks yet"
            text="Add a photo, then tag the products worn in it."
            action={
              canEdit ? (
                <Button className={BUTTON} onClick={() => setPicking(true)}>
                  Add a look
                </Button>
              ) : undefined
            }
          />
        </div>
      ) : (
        <section aria-label="Looks" className="flex flex-col gap-3">
          <p className="text-xs text-muted-foreground tabular-nums">{`${data.looks.length} of ${data.max} looks. The store shows them in this order.`}</p>
          <SortableList
            items={data.looks}
            getId={(l) => l.id}
            getLabel={(l) => l.title || "Untitled look"}
            label="Looks, in runway order"
            draggable
            pending={reorder.isPending}
            readOnly={!canEdit}
            onReorder={onReorder}
            renderItem={(l) => (
              <LookRow look={l} canEdit={canEdit} onProblem={setProblem} />
            )}
          />
        </section>
      )}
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
