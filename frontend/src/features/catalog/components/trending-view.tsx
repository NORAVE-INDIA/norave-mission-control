"use client";

import { Star } from "lucide-react";
import Link from "next/link";
import { memo, useCallback, useId, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { PxSelect } from "@/components/shared/px-select";
import { PageHeader } from "@/components/shared/page-header";
import { SortableList } from "@/components/shared/sortable-list";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { RAIL_STYLES, useReorderTrending, useSaveRail, useStar, useTrending, type TrendingItem, type TrendingRail } from "../api/trending";
import { ProductThumb } from "./product-row-parts";
import { RailPicturesDialog } from "./rail-pictures-dialog";

const BUTTON = "h-11 px-4 sm:h-9";
const EYEBROW_MAX = 40;
const HEADING_MAX = 80;

type RowProps = { item: TrendingItem; canManage: boolean; onUnstar: (item: TrendingItem) => void; onPictures: (item: TrendingItem) => void };

const StarredRow = memo(function StarredRow({ item, canManage, onUnstar, onPictures }: RowProps) {
  const pics = item.pictures;
  const count = [pics.front, pics.back, pics.side].filter(Boolean).length;
  return (
    <div className={cn("flex min-w-0 items-center gap-3", !item.on_store && "opacity-60")}>
      <ProductThumb url={item.image_url} />
      <div className="min-w-0 flex-1">
        <Link href={`/products/${item.product_id}`} className="flex min-h-11 flex-col justify-center truncate text-sm font-medium text-foreground underline-offset-4 hover:underline focus-visible:underline">
          {item.name}
          <span className="truncate text-xs font-normal text-muted-foreground">{item.starred_by_name ? `Starred by ${item.starred_by_name}` : "Starred"}</span>
          <span className="truncate text-xs font-normal text-muted-foreground">{count ? `Clothing rail: ${count} cut-out${count > 1 ? "s" : ""}, ${pics.hang === "hanger" ? "on a hanger" : "on a strap"}` : "Clothing rail: normal photo in a frame"}</span>
        </Link>
      </div>
      {item.on_store ? null : <Badge variant="outline">Not on the store</Badge>}
      {canManage ? (
        <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Rail pictures for ${item.name}`} onClick={() => onPictures(item)}>
          Pictures
        </Button>
      ) : null}
      {canManage ? (
        <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Unstar ${item.name}`} onClick={() => onUnstar(item)}>
          Unstar
        </Button>
      ) : null}
    </div>
  );
});

/** A still picture of the rail: a rod with the starred pieces hanging in order. */
function RailPreview({ items }: { items: readonly TrendingItem[] }) {
  const shown = items.filter((i) => i.on_store);
  return (
    <div aria-hidden className="overflow-hidden border border-border bg-surface px-4 pt-5 pb-4">
      <div className="h-1.5 rounded-full bg-foreground" />
      <div className="-mt-0.5 flex justify-center gap-3 overflow-hidden">
        {shown.map((i, n) => (
          <div key={i.product_id} className={cn("flex shrink-0 flex-col items-center", n % 2 ? "-rotate-3" : "rotate-2")}>
            <span className="h-3 w-px bg-muted-foreground" />
            <ProductThumb url={i.image_url} size="size-14" />
          </div>
        ))}
      </div>
      <p className="mt-3 text-center text-xs text-muted-foreground">{shown.length ? `${shown.length} on the rail` : "Nothing hangs on the rail yet"}</p>
    </div>
  );
}

type SettingsProps = { rail: TrendingRail; canManage: boolean; onSaved: (message: string) => void };

/** The switch and the two lines of words above the rail. Saved together with one button. Keyed by the save time, so a fresh save starts it again from the saved words. */
function RailSettings({ rail, canManage, onSaved }: SettingsProps) {
  const id = useId();
  const save = useSaveRail();
  const [enabled, setEnabled] = useState(rail.enabled);
  const [eyebrow, setEyebrow] = useState(rail.eyebrow);
  const [heading, setHeading] = useState(rail.heading);
  const [style, setStyle] = useState<TrendingRail["style"]>(rail.style);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const dirty = enabled !== rail.enabled || eyebrow !== rail.eyebrow || heading !== rail.heading || style !== rail.style;
  const busy = save.isPending;

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setErrors({});
    // A save remounts this form (it is keyed by the save time), so the message is sent from the promise, which
    // still settles after the unmount, unlike the mutate callbacks.
    save
      .mutateAsync({ enabled, eyebrow, heading, style })
      .then((r) => onSaved(r.enabled ? "Saved. The rail shows on the home page." : "Saved. The rail is hidden from the home page."))
      .catch((err: unknown) => setErrors(err instanceof ApiError && err.fields ? err.fields : { form: `That did not save. ${errorMessage(err)}` }));
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4 border border-border p-4 sm:p-5">
      <fieldset disabled={!canManage || busy} className="m-0 grid min-w-0 gap-4 border-0 p-0">
        <div className="flex min-h-11 items-center gap-3">
          <Switch id={`${id}-on`} checked={enabled} onCheckedChange={setEnabled} aria-describedby={`${id}-state`} />
          <label htmlFor={`${id}-on`} className="text-sm font-medium text-foreground">
            Show the rail on the home page
          </label>
        </div>
        <p id={`${id}-state`} className="-mt-2 text-xs text-muted-foreground">
          {enabled ? "Shoppers see the starred pieces on the home page." : "Off, shoppers do not see the rail."}
        </p>
        <div className="grid gap-1.5">
          <Label htmlFor={`${id}-style`}>Rail style</Label>
          <PxSelect id={`${id}-style`} value={style} onChange={(v) => setStyle(v as TrendingRail["style"])} items={RAIL_STYLES} invalid={!!errors.style} describedBy={`${id}-style-note`} className="h-11 w-full sm:h-9 md:w-80" />
          <p id={`${id}-style-note`} className={cn("text-xs", errors.style ? "text-danger" : "text-muted-foreground")}>
            {errors.style ?? (style === "clothing" ? "Each piece hangs as its cut-out. Add cut-outs with Pictures on each starred product." : "Each piece hangs on a leather board, turning in 3D.")}
          </p>
        </div>
        <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
          <div className="grid gap-1.5">
            <Label htmlFor={`${id}-eyebrow`}>Small line above</Label>
            <Input id={`${id}-eyebrow`} value={eyebrow} maxLength={EYEBROW_MAX} onChange={(e) => setEyebrow(e.target.value)} aria-invalid={!!errors.eyebrow} className="h-11 sm:h-9" />
            <p className={cn("text-xs", errors.eyebrow ? "text-danger" : "text-muted-foreground")}>{errors.eyebrow ?? `${eyebrow.length} of ${EYEBROW_MAX}`}</p>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor={`${id}-heading`}>Heading</Label>
            <Input id={`${id}-heading`} value={heading} maxLength={HEADING_MAX} onChange={(e) => setHeading(e.target.value)} aria-invalid={!!errors.heading} className="h-11 sm:h-9" />
            <p className={cn("text-xs", errors.heading ? "text-danger" : "text-muted-foreground")}>{errors.heading ?? `${heading.length} of ${HEADING_MAX}`}</p>
          </div>
        </div>
      </fieldset>
      {errors.form ? <p role="alert" className="text-sm text-danger">{errors.form}</p> : null}
      {canManage ? (
        <div className="flex justify-end">
          <Button type="submit" className={cn(BUTTON, "w-full sm:w-auto")} disabled={!dirty || busy}>
            {busy ? "Saving" : "Save"}
          </Button>
        </div>
      ) : null}
    </form>
  );
}

export function TrendingSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="flex flex-col gap-6">
      <Skeleton className="h-40 w-full" />
      <div className="divide-y divide-border border border-border">
        {Array.from({ length: 4 }, (_, i) => (
          <div key={i} className="flex items-center gap-3 px-4 py-3">
            <Skeleton className="size-12 shrink-0" />
            <div className="flex flex-1 flex-col gap-2">
              <Skeleton className={cn("h-4", skeletonWidth(i))} />
              <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

/** The Trending page: the rail's switch and words, and the starred products in rail order. */
export function TrendingView() {
  const { can } = useSession();
  const canManage = can("catalog.manage");
  const trending = useTrending();
  const reorder = useReorderTrending();
  const star = useStar();
  const [notice, showNotice] = useTransientMessage(5000);
  const [problem, setProblem] = useState<string | null>(null);
  const [picturing, setPicturing] = useState<TrendingItem | null>(null);
  const onPictures = useCallback((item: TrendingItem) => setPicturing(item), []);

  const onReorder = (ids: string[]) => {
    setProblem(null);
    reorder.mutate(ids, { onError: (e) => setProblem(e instanceof ApiError && e.code === "STALE_ORDER" ? e.message : `The order was not saved. ${errorMessage(e)}`) });
  };
  const onUnstar = useCallback(
    (item: TrendingItem) => {
      setProblem(null);
      star.mutate(
        { id: item.product_id, name: item.name, star: false },
        { onSuccess: () => showNotice(`${item.name} is off the trending rail.`), onError: (e) => setProblem(`That did not save. ${errorMessage(e)}`) },
      );
    },
    [star, showNotice],
  );

  const data = trending.data;
  return (
    <>
      <PageHeader title="Trending" description="Starred products hang on a rail on the store's home page, in this order. Changes show at once." />
      <p role="status" aria-live="polite" className={notice || problem ? cn("mb-4 border px-4 py-3 text-sm", problem ? "border-danger text-danger" : "border-border bg-surface text-foreground") : "sr-only"}>
        {problem ?? notice}
      </p>
      {trending.isPending ? (
        <TrendingSkeleton />
      ) : trending.isError && !data ? (
        <div className="border border-border">
          <EmptyState icon={Star} title="The rail did not load" text={errorMessage(trending.error)} action={<Button variant="outline" className={BUTTON} onClick={() => void trending.refetch()}>Try again</Button>} />
        </div>
      ) : data ? (
        <div className="flex flex-col gap-6">
          <RailSettings key={data.rail.updated_at} rail={data.rail} canManage={canManage} onSaved={showNotice} />
          <RailPreview items={data.items} />
          <section aria-labelledby="starred-heading" className="flex flex-col gap-3">
            <div className="flex items-baseline justify-between gap-3">
              <h2 id="starred-heading" className="font-display text-lg text-foreground">Starred</h2>
              <span className="text-xs text-muted-foreground tabular-nums">{`${data.items.length} of ${data.max}`}</span>
            </div>
            {data.items.length >= data.max ? <p className="text-xs text-muted-foreground">{`The rail holds ${data.max}. Unstar one to add another.`}</p> : null}
            {data.items.length === 0 ? (
              <div className="border border-border">
                <EmptyState icon={Star} title="Nothing is starred yet" text="Star a product from the Products list or its editor and it hangs here." action={<Link href="/products" className="inline-flex h-11 items-center border border-border px-4 text-sm sm:h-9">Go to Products</Link>} />
              </div>
            ) : (
              <SortableList items={data.items} getId={(i) => i.product_id} getLabel={(i) => i.name} label="Starred products, in rail order" pending={reorder.isPending} readOnly={!canManage} onReorder={onReorder} renderItem={(i) => <StarredRow item={i} canManage={canManage} onUnstar={onUnstar} onPictures={onPictures} />} />
            )}
          </section>
        </div>
      ) : null}
      {picturing ? <RailPicturesDialog key={picturing.product_id} item={picturing} open onOpenChange={(o) => !o && setPicturing(null)} onSaved={showNotice} /> : null}
    </>
  );
}
