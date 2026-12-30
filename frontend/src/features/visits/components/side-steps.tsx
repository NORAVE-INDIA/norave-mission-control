"use client";

import { Users } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import Link from "next/link";

import { Panel } from "@/components/shared/panel";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { useFunnel } from "../api/hooks";
import type { FunnelStep } from "../api/schemas";
import { countOf, isThin, thinNote } from "../lib/demand";
import { funnelRows, rangeError, sideHref, type FunnelRow, type Range } from "../lib/visits";

/** Fewer visits than this on a side say little yet, as on Demand. */
const THIN = 100;

const HIS = { side: "men", name: "Men", ink: "bg-chart-1" } as const;
const HERS = { side: "women", name: "Women", ink: "bg-chart-2" } as const;

function Bar({ who, row, index }: { who: typeof HIS | typeof HERS; row: FunnelRow | undefined; index: number }) {
  const reduce = useReducedMotion();
  const share = (row?.bar ?? 0) / 100;
  return (
    <div className="grid grid-cols-[3.5rem_1fr_6rem] items-center gap-3">
      <span className="text-xs text-muted-foreground">{who.name}</span>
      <span aria-hidden className="h-2.5 bg-surface">
        <motion.span
          className={cn("block h-full origin-left", who.ink)}
          initial={{ scaleX: reduce ? share : 0 }}
          animate={{ scaleX: share }}
          transition={{ duration: 0.7, ease, delay: reduce ? 0 : index * 0.06 }}
        />
      </span>
      <span className="text-right text-xs text-muted-foreground tabular-nums">
        {(row?.count ?? 0).toLocaleString("en-IN")} <span className="ml-1.5 inline-block w-10 text-sm text-foreground">{row?.bar ?? 0}%</span>
      </span>
    </div>
  );
}

/**
 * Men beside Women, step by step (H7b), after 21st's Paired Bars: each bar is a share of that side's own visits, so a
 * busy side and a quiet one compare fairly.
 */
export function SideSteps({ range }: { range: Range }) {
  const his = useFunnel(range.from, range.to, true, HIS.side);
  const hers = useFunnel(range.from, range.to, true, HERS.side);
  const error = his.error ?? hers.error;
  const visits = (steps: readonly FunnelStep[] | undefined) => steps?.[0]?.count ?? 0;
  const [men, women] = [visits(his.data?.steps), visits(hers.data?.steps)];
  const ready = his.data && hers.data;
  const hersRows = funnelRows(hers.data?.steps ?? []);
  return (
    <Panel title="Men beside Women" icon={Users} description="Each step as a share of the visits to that side. A visit to both counts in each.">
      {error && !ready ? (
        <p role="alert" className="py-6 text-sm text-danger">{rangeError(error)}</p>
      ) : !ready ? (
        <SideStepsSkeleton />
      ) : men + women === 0 ? (
        <p className="text-sm text-muted-foreground">Nobody opened either side in these days.</p>
      ) : (
        <div className="grid gap-5">
          <p className="flex flex-wrap gap-x-5 gap-y-1">
            {[{ ...HIS, n: men }, { ...HERS, n: women }].map((w) => (
              <Link key={w.side} href={sideHref(range, w.side)} className="inline-flex min-h-11 items-center gap-2 text-sm text-foreground underline-offset-4 hover:underline sm:min-h-0">
                <span aria-hidden className={cn("size-2.5", w.ink)} />
                {w.name}, {countOf(w.n, "visit", "visits")}
              </Link>
            ))}
          </p>
          <ol aria-label="Men and women, step by step" className="grid gap-5">
            {funnelRows(his.data.steps).slice(1).map((r, i) => (
              <li key={r.key} className="grid gap-1.5">
                <span className="text-sm text-foreground">{r.label}</span>
                <Bar who={HIS} row={r} index={i} />
                <Bar who={HERS} row={hersRows.find((h) => h.key === r.key)} index={i} />
              </li>
            ))}
          </ol>
          {isThin(men, THIN) || isThin(women, THIN) ? <p className="border-t border-border pt-3 text-xs text-muted-foreground">{thinNote(THIN)}</p> : null}
        </div>
      )}
    </Panel>
  );
}

function SideStepsSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-5">
      {Array.from({ length: 6 }, (_, i) => (
        <div key={i} className="grid gap-2">
          <Skeleton className={`h-4 ${skeletonWidth(i)} max-w-48`} />
          <Skeleton className="h-2.5" />
          <Skeleton className={`h-2.5 ${skeletonWidth(i + 2)}`} />
        </div>
      ))}
    </div>
  );
}
