"use client";

import { ExternalLink, House, Info, Shirt, Star, type LucideIcon } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { useSearchParams } from "next/navigation";
import { useCallback, useId, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { SideTabs, type Side } from "@/components/shared/side-tabs";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { useSession } from "@/features/auth/components/session-provider";
import { WomensSideNote } from "@/features/site/components/womens-side-note";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { ApiError, errorMessage } from "@/lib/api/client";
import { duration, ease, easeInOut } from "@/lib/motion";
import { storeBase } from "@/lib/seo";
import { cn } from "@/lib/utils";

import { RAIL_STYLES, useRailStyle, useSaveRail, useTrending, type TrendingRail } from "../api/trending";
import { useUnsavedGuard } from "../lib/unsaved-guard";
import { ClothingRailSection } from "./clothing-rail-section";
import { StarredSection } from "./starred-section";

const BUTTON = "h-11 px-4 sm:h-9";
const EYEBROW_MAX = 40;
const HEADING_MAX = 80;

const HREFS = { men: "/trending", women: "/trending?side=women" };
/** Where each side's rail hangs. */
const PLACE = { men: "the home page", women: "the women's front page" };

const RAIL_ICONS: Record<TrendingRail["style"], LucideIcon> = { hanging: Star, clothing: Shirt };
const RAIL_CHOICES = RAIL_STYLES.map((o) => ({ ...o, icon: RAIL_ICONS[o.value] }));

/**
 * The toggle between the two rails. Each keeps its own products; switching shows the other on the home page at
 * once, and the list below follows it.
 */
function RailToggle({ style, canManage, onChanged }: { style: TrendingRail["style"]; canManage: boolean; onChanged: (msg: string | null, problem?: string) => void }) {
  const save = useRailStyle();
  const pick = (next: TrendingRail["style"]) => {
    if (next === style || save.isPending) return;
    onChanged(null);
    save.mutate(next, {
      onSuccess: () => onChanged(next === "clothing" ? "The home page shows the clothing rail." : "The home page shows the hanging rail."),
      onError: (e) => onChanged(null, `The rail did not switch. ${errorMessage(e)}`),
    });
  };
  const line = save.isPending ? "Switching the rail." : !canManage ? "Only owners, admins and editors switch the rail." : "The one in black is live on the home page. Each rail keeps its own products, so switching loses nothing.";
  const base = storeBase();
  return (
    <section aria-labelledby="rail-toggle-heading" className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="rail-toggle-heading" className="flex items-center gap-2 text-sm font-medium text-foreground">
          <TitleIcon icon={House} />
          Rail on the home page
        </h2>
        {base ? (
          <a href={base} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center gap-1.5 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-0">
            See it on the store
            <ExternalLink aria-hidden className="size-3.5" strokeWidth={1.5} />
          </a>
        ) : null}
      </div>
      <ChoiceToggle
        label="Rail on the home page"
        options={RAIL_CHOICES}
        value={style}
        onChange={pick}
        disabled={!canManage}
        className="sm:inline-grid sm:w-auto sm:self-start"
        itemClassName="sm:min-w-56"
      />
      <p role="status" aria-live="polite" className="flex items-start gap-1.5 text-xs text-muted-foreground">
        <Info aria-hidden className="mt-px size-3.5 shrink-0" strokeWidth={1.5} />
        {line}
      </p>
    </section>
  );
}

type SettingsProps = { side: Side; rail: TrendingRail; canManage: boolean; onSaved: (message: string) => void };

/** The switch and the two lines of words above the rail. Saved together with one button. Keyed by the save time, so a fresh save starts it again from the saved words. */
function RailSettings({ side, rail, canManage, onSaved }: SettingsProps) {
  const id = useId();
  const save = useSaveRail(side);
  const [enabled, setEnabled] = useState(rail.enabled);
  const [eyebrow, setEyebrow] = useState(rail.eyebrow);
  const [heading, setHeading] = useState(rail.heading);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const dirty = enabled !== rail.enabled || eyebrow !== rail.eyebrow || heading !== rail.heading;
  const busy = save.isPending;
  const guard = useUnsavedGuard(canManage && dirty);

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setErrors({});
    // A save remounts this form (it is keyed by the save time), so the message is sent from the promise, which
    // still settles after the unmount, unlike the mutate callbacks.
    save
      .mutateAsync({ enabled, eyebrow, heading })
      .then((r) => onSaved(r.enabled ? `Saved. The rail shows on ${PLACE[side]}.` : `Saved. The rail is hidden from ${PLACE[side]}.`))
      .catch((err: unknown) => setErrors(err instanceof ApiError && err.fields ? err.fields : { form: `That did not save. ${errorMessage(err)}` }));
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4 border border-border p-4 sm:p-5">
      <fieldset disabled={!canManage || busy} className="m-0 grid min-w-0 gap-4 border-0 p-0">
        <div className="flex min-h-11 items-center gap-3">
          <Switch id={`${id}-on`} checked={enabled} onCheckedChange={setEnabled} aria-describedby={`${id}-state`} />
          <label htmlFor={`${id}-on`} className="text-sm font-medium text-foreground">
            {`Show the rail on ${PLACE[side]}`}
          </label>
        </div>
        <p id={`${id}-state`} className="-mt-2 text-xs text-muted-foreground">
          {enabled ? `Shoppers see the starred pieces on ${PLACE[side]}.` : "Off, shoppers do not see the rail."}
        </p>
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
      ) : (
        <p className="text-sm text-muted-foreground">Only owners, admins and editors change the rail, its words and its products.</p>
      )}
      <ConfirmDialog open={guard.leaving !== null} onOpenChange={(o) => !o && guard.stay()} title="Leave without saving?" description="The words above the rail are not saved. If you leave now they are lost." confirmLabel="Leave" onConfirm={guard.leave} destructive />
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

type PanelProps = { side: Side; onNotice: (msg: string) => void; onProblem: (msg: string | null) => void };

/** One side's rail: its switch and words, and its pieces in rail order. Only the men's can be a clothing rail. */
function RailPanel({ side, onNotice, onProblem }: PanelProps) {
  const { can } = useSession();
  const canManage = can("catalog.manage");
  const trending = useTrending(side);
  const onToggled = useCallback(
    (msg: string | null, fail?: string) => {
      onProblem(fail ?? null);
      if (msg) onNotice(msg);
    },
    [onNotice, onProblem],
  );

  const data = trending.data;
  if (trending.isPending) return <TrendingSkeleton />;
  if (!data) {
    return (
      <div className="border border-border">
        <EmptyState icon={Star} title="The rail did not load" text={errorMessage(trending.error)} action={<Button variant="outline" className={BUTTON} onClick={() => void trending.refetch()}>Try again</Button>} />
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-6">
      {side === "women" ? <WomensSideNote path="/women" /> : <RailToggle style={data.rail.style} canManage={canManage} onChanged={onToggled} />}
      <RailSettings key={data.rail.updated_at} side={side} rail={data.rail} canManage={canManage} onSaved={onNotice} />
      {side === "men" && data.rail.style === "clothing" ? (
        <ClothingRailSection items={data.clothing} max={data.max} canManage={canManage} onNotice={onNotice} onProblem={onProblem} />
      ) : (
        <StarredSection side={side} items={data.items} max={data.max} canManage={canManage} onNotice={onNotice} onProblem={onProblem} />
      )}
    </div>
  );
}

/** The Trending page: one rail for each side of the store, picked in the address (?side=women). */
export function TrendingView() {
  const side: Side = useSearchParams().get("side") === "women" ? "women" : "men";
  const [notice, showNotice] = useTransientMessage(5000);
  // A problem belongs to the rail it happened on, so it goes when the other side opens.
  const [failed, setFailed] = useState<{ side: Side; text: string } | null>(null);
  const setProblem = useCallback((text: string | null) => setFailed(text === null ? null : { side, text }), [side]);
  const problem = failed?.side === side ? failed.text : null;
  return (
    <>
      <PageHeader title="Trending" description="A rail of chosen products on the front of the store. Men and Women each have their own, with their own products and words. Changes show at once." />
      <SideTabs label="Whose rail" side={side} hrefs={HREFS} className="mb-6" />
      <p role="status" aria-live="polite" className={notice || problem ? cn("mb-4 border px-4 py-3 text-sm", problem ? "border-danger text-danger" : "border-border bg-surface text-foreground") : "sr-only"}>
        {problem ?? notice}
      </p>
      <AnimatePresence mode="wait" initial={false}>
        <motion.div key={side} initial={{ opacity: 0 }} animate={{ opacity: 1, transition: { duration: duration.menu, ease } }} exit={{ opacity: 0, transition: { duration: duration.fast / 2, ease: easeInOut } }}>
          <RailPanel side={side} onNotice={showNotice} onProblem={setProblem} />
        </motion.div>
      </AnimatePresence>
    </>
  );
}
