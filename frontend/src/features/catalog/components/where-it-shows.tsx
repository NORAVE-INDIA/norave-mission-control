"use client";

import { Layers, Plus, Search, TriangleAlert, X } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import Link from "next/link";
import { memo, useMemo, useState, type Ref } from "react";

import { QuickEdit } from "@/components/shared/quick-edit";
import { Reveal } from "@/components/shared/reveal";
import { Skeleton } from "@/components/ui/skeleton";
import { Input } from "@/components/ui/input";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";
import { duration, ease, easeInOut } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { useProductCategories, useSetProductCategory } from "../api/collection-hooks";
import type { ProductCategory } from "../api/collection-schemas";
import { useProductLooks } from "../api/looks";
import type { Product } from "../api/schemas";
import { jumpToSection } from "../lib/use-active-section";

const LABEL = "tracking-label text-[0.65rem] uppercase text-muted-foreground";
/** Past this many chips the row stops moving each one (no per item motion in long lists). */
const MOVE_UP_TO = 9;

type ChipProps = { ref?: Ref<HTMLLIElement>; c: ProductCategory; canChange: boolean; saving: boolean; busy: boolean; still: boolean; onRemove: (c: ProductCategory) => void };

// popLayout measures each leaving chip through its ref.
const Chip = memo(function Chip({ ref, c, canChange, saving, busy, still, onRemove }: ChipProps) {
  return (
    <motion.li
      ref={ref}
      layout={still ? false : "position"}
      initial={still ? false : { opacity: 0, scale: 0.96 }}
      animate={{ opacity: 1, scale: 1 }}
      exit={still ? undefined : { opacity: 0, scale: 0.96, transition: { duration: duration.fast * 0.6, ease } }}
      transition={{ duration: duration.fast, ease }}
      className={cn("inline-flex min-h-9 items-center gap-1.5 border pl-3 text-sm", c.waiting ? "border-dashed border-border-strong" : "border-border", canChange ? "pr-0" : "pr-3", busy && "opacity-50")}
    >
      <Link href={`/collections/${c.id}`} className="text-foreground underline-offset-4 outline-none hover:underline focus-visible:underline">
        {c.name}
      </Link>
      {c.waiting ? <span className="text-xs text-muted-foreground">{c.status === "draft" ? "not on the store yet" : "waits for publish"}</span> : null}
      {canChange ? (
        <button
          type="button"
          aria-label={`Take it out of ${c.name}`}
          disabled={saving}
          onClick={() => onRemove(c)}
          className="flex size-9 items-center justify-center text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset disabled:cursor-not-allowed"
        >
          <X aria-hidden strokeWidth={1.5} className="size-3.5" />
        </button>
      ) : null}
    </motion.li>
  );
});

/** The categories the product is not in yet, with a search when there are many; tapping one adds it. */
function AddList({ items, onAdd }: { items: ProductCategory[]; onAdd: (c: ProductCategory) => void }) {
  const [q, setQ] = useState("");
  const shown = items.filter((c) => c.name.toLowerCase().includes(q.trim().toLowerCase()));
  return (
    <div className="grid gap-3">
      {items.length > 6 ? (
        <div className="relative">
          <Search aria-hidden strokeWidth={1.5} className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input aria-label="Search the categories" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search the categories" autoComplete="off" className="h-11 pl-9 text-base sm:h-9 sm:text-sm" />
        </div>
      ) : null}
      {shown.length === 0 ? (
        <p className="text-sm text-muted-foreground">{items.length === 0 ? "It is in every category already." : "No category is called that."}</p>
      ) : (
        <ul className="-mx-4 divide-y divide-border">
          {shown.map((c) => (
            <li key={c.id}>
              <button type="button" onClick={() => onAdd(c)} className="flex min-h-11 w-full items-center gap-3 px-4 py-2 text-left text-sm text-foreground outline-none transition-colors duration-150 hover:bg-surface focus-visible:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset">
                <Layers aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground" />
                <span className="min-w-0 flex-1 truncate">{c.name}</span>
                {c.status === "draft" ? <span className="shrink-0 text-xs text-muted-foreground">Not on the store yet</span> : null}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function PanelSkeleton() {
  return (
    <div aria-busy aria-label="Loading where it shows" className="flex flex-wrap gap-2">
      {/* Chip sized, varied like the W rule. */}
      {["w-24", "w-32", "w-20"].map((w) => (
        <Skeleton key={w} className={cn("h-9", w)} />
      ))}
    </div>
  );
}

/**
 * Where the piece shows on the store, under its facts: the categories it is in (add and take out right here; a live
 * category keeps the change until it is published), a warning when a live piece is in no category on the store, and
 * the looks it is in. Trending is the star in the header.
 */
export function WhereItShows({ product }: { product: Product }) {
  const { can } = useSession();
  const cats = useProductCategories(product.id);
  const looks = useProductLooks(product.id);
  const set = useSetProductCategory(product.id);
  const reduce = useReducedMotion();
  const [adding, setAdding] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const canChange = can("catalog.manage") && !product.deleted_at;
  const items = useMemo(() => cats.data?.items ?? [], [cats.data]);
  const inNow = items.filter((c) => c.in);
  const addable = items.filter((c) => !c.in && c.status !== "archived");
  const live = product.status === "active";
  const homeless = live && cats.data !== undefined && !items.some((c) => c.on_store);
  const busyId = set.isPending ? set.variables?.collectionId : undefined;
  const still = !!reduce || inNow.length > MOVE_UP_TO;
  const change = (c: ProductCategory, on: boolean) => {
    setProblem(null);
    set.mutate({ collectionId: c.id, on }, { onError: (e) => setProblem(`${c.name} did not change. ${errorMessage(e)}`) });
  };
  const lookCount = looks.data?.looks.length ?? 0;
  const looksLabel = looks.data ? (lookCount === 0 ? "In no look" : lookCount === 1 ? "In 1 look" : `In ${lookCount} looks`) : "Looks";
  const swap = { initial: { opacity: 0 }, animate: { opacity: 1, transition: { duration: duration.fast, ease } }, exit: { opacity: 0, transition: { duration: duration.fast * 0.6, ease: easeInOut } } };

  return (
    <section aria-labelledby="where-it-shows" className="grid gap-3 border border-border p-4 sm:px-5">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 id="where-it-shows" className={LABEL}>
          Where it shows
        </h2>
        <button type="button" onClick={() => jumpToSection("lookbook")} className="text-xs text-muted-foreground underline-offset-4 outline-none hover:text-foreground hover:underline focus-visible:underline">
          <AnimatePresence mode="wait" initial={false}>
            <motion.span key={looksLabel} className="inline-block" initial={{ opacity: 0 }} animate={{ opacity: 1, transition: { duration: duration.fast, ease } }} exit={{ opacity: 0, transition: { duration: duration.fast * 0.6, ease: easeInOut } }}>
              {looksLabel}
            </motion.span>
          </AnimatePresence>
        </button>
      </div>
      {/* Loading, a problem and the list cross fade, so the chips arrive rather than appear. */}
      <AnimatePresence mode="wait" initial={false}>
      {cats.isPending ? (
        <motion.div key="loading" {...swap}>
          <PanelSkeleton />
        </motion.div>
      ) : cats.isError ? (
        <motion.p key="error" {...swap} role="alert" className="text-sm text-danger">
          The categories did not load. {errorMessage(cats.error)}
        </motion.p>
      ) : (
        <motion.ul key="list" {...swap} aria-label="Categories it is in" className="flex flex-wrap items-center gap-2">
          <AnimatePresence initial={false} mode="popLayout">
            {inNow.map((c) => (
              <Chip key={c.id} c={c} canChange={canChange} saving={set.isPending} busy={busyId === c.id} still={still} onRemove={(x) => change(x, false)} />
            ))}
            {inNow.length === 0 ? (
              <motion.li key="none" {...swap} className="text-sm text-muted-foreground">
                In no category
              </motion.li>
            ) : null}
          </AnimatePresence>
          {canChange && addable.length > 0 ? (
            <motion.li layout={still ? false : "position"} transition={{ duration: duration.fast, ease }}>
              <QuickEdit
                open={adding}
                onOpenChange={setAdding}
                title="Add to a category"
                description="A live category shows it once the category is published."
                trigger={
                  <button type="button" disabled={set.isPending} className="inline-flex min-h-9 items-center gap-1.5 border border-dashed border-border px-3 text-sm text-foreground outline-none transition-colors hover:border-border-strong focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50 data-popup-open:bg-surface">
                    <Plus aria-hidden strokeWidth={1.5} className="size-3.5" />
                    Add to a category
                  </button>
                }
              >
                <AddList
                  items={addable}
                  onAdd={(c) => {
                    setAdding(false);
                    change(c, true);
                  }}
                />
              </QuickEdit>
            </motion.li>
          ) : null}
        </motion.ul>
      )}
      </AnimatePresence>
      <Reveal show={homeless}>
        <p className="flex items-start gap-1.5 text-xs text-danger">
          <TriangleAlert aria-hidden strokeWidth={1.5} className="mt-px size-3.5 shrink-0" />
          It is on the store but in no category there, so shoppers only find it in Shop and search.
        </p>
      </Reveal>
      <p role="status" className="sr-only">
        {set.isPending ? "Saving" : ""}
      </p>
      <Reveal show={!!problem}>
        <p role="alert" className="text-xs text-danger">
          {problem}
        </p>
      </Reveal>
      {!can("catalog.manage") ? <p className="text-xs text-muted-foreground">Only owners, admins and editors change categories.</p> : null}
    </section>
  );
}
