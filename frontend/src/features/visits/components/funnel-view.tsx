"use client";

import { Filter, LayoutGrid, Rows3 } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { memo, useMemo } from "react";

import { AiReading } from "@/components/shared/ai-reading";
import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { FilterChips } from "@/components/shared/filter-chips";
import { PageHeader } from "@/components/shared/page-header";
import { Panel } from "@/components/shared/panel";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { ease } from "@/lib/motion";

import { useFunnel } from "../api/hooks";
import type { CollectionRow } from "../api/schemas";
import { funnelFacts } from "../lib/funnel-facts";
import { funnelRows, parseRange, pickOf, sideLabel, SIDES, type FunnelRow } from "../lib/visits";
import { FunnelShape } from "./charts/funnel-shape";
import { RankBars } from "./charts/rank-bars";
import { CountUp } from "./count-up";
import { DateRangeField } from "./date-range-field";
import { RangeFailed } from "./range-failed";
import { SideSteps } from "./side-steps";
import { SIDE_CHIPS } from "./visit-parts";

const Step = memo(function Step({ row, index }: { row: FunnelRow; index: number }) {
  const reduce = useReducedMotion();
  return (
    <li className="grid gap-2">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <span className="text-sm text-foreground">{row.label}</span>
        <span className="flex items-baseline gap-3">
          {row.kept !== null ? <span className="text-xs text-muted-foreground tabular-nums">{row.kept}% {row.keptOf === "visits" ? "of visits" : "carried on"}</span> : null}
          <CountUp value={row.count} className="font-display text-2xl leading-none text-foreground tabular-nums" />
        </span>
      </div>
      <div className="h-3 bg-surface" aria-hidden>
        <motion.div
          className="h-full origin-left bg-foreground"
          initial={{ scaleX: reduce ? row.bar / 100 : 0 }}
          animate={{ scaleX: row.bar / 100 }}
          transition={{ duration: 0.7, ease, delay: reduce ? 0 : index * 0.08 }}
        />
      </div>
    </li>
  );
});

function FunnelSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-6">
      {Array.from({ length: 4 }, (_, i) => (
        <div key={i} className="grid gap-2">
          <div className="flex justify-between gap-4">
            <Skeleton className={`h-4 ${skeletonWidth(i)} max-w-48`} />
            <Skeleton className="h-6 w-14" />
          </div>
          <Skeleton className={`h-3 ${skeletonWidth(i + 2)}`} />
        </div>
      ))}
    </div>
  );
}

/** The Funnel page: how many came, looked, chose a size, added to the bag, opened checkout and paid, and which collections pulled people in. */
export function FunnelView() {
  const { params, go } = useListParams();
  const range = parseRange(params);
  const side = pickOf(params.get("side"), SIDES);
  const funnel = useFunnel(range.from, range.to, true, side);
  const rows = useMemo(() => funnelRows(funnel.data?.steps ?? []), [funnel.data]);

  const columns = useMemo<Column<CollectionRow>[]>(
    () => [
      { id: "name", header: "Collection", cell: (c) => <span className="font-medium text-foreground">{c.name}</span> },
      { id: "visits", header: "Visits", className: "tabular-nums", cell: (c) => <span className="text-sm">{c.visits.toLocaleString("en-IN")}</span> },
      { id: "products", header: "Products opened", className: "tabular-nums", cell: (c) => <span className="text-sm">{c.products.toLocaleString("en-IN")}</span> },
      { id: "sizes", header: "Sizes chosen", className: "tabular-nums", cell: (c) => <span className="text-sm">{c.sizes.toLocaleString("en-IN")}</span> },
    ],
    [],
  );
  const empty = funnel.data !== undefined && (rows.length === 0 || rows[0].count === 0);
  const collections = funnel.data?.collections ?? [];

  return (
    <>
      <PageHeader title="Funnel" description="How far people get, from opening the store to adding something to the bag, opening checkout and paying. Pick up to 6 months." />
      <div className="mb-6 grid min-w-0 gap-4">
        <DateRangeField value={range} onChange={(r) => go({ from: r.from, to: r.to })} />
        <FilterChips label="Which side they opened" allLabel="Any side" options={SIDE_CHIPS} value={side} onChange={(v) => go({ side: v })} />
      </div>
      {funnel.error && !funnel.data ? (
        <RangeFailed icon={Filter} title="The funnel did not load" error={funnel.error} onRetry={() => void funnel.refetch()} onReset={() => go({ from: "", to: "" })} />
      ) : (
        <div className="grid gap-6">
          <Panel title="From visit to paid" icon={Filter} description="The shape follows visits to a product, a size, a list or the bag, checkout and paying. Test orders are left out of Paid. Under it, each step against everyone who visited, and how many of the step before carried on.">
            {!funnel.data ? (
              <FunnelSkeleton />
            ) : empty ? (
              <EmptyState icon={Filter} title="No visits in these days" text={side ? "No visit matches this side. Pick other days, or any side." : "Pick other days to see how far people got."} />
            ) : (
              <div className="grid gap-8">
                <FunnelShape steps={funnel.data.steps} />
                <ol aria-label="Funnel steps" className="grid gap-6 border-t border-border pt-6">
                  {rows.map((r, i) => (
                    <Step key={r.key} row={r} index={i} />
                  ))}
                </ol>
                {/* While new days load the old numbers still show: nothing is read until they arrive. */}
                <div className="border-t border-border pt-6">
                  <AiReading
                    field="funnel.read"
                    facts={funnel.isPlaceholderData ? "" : funnelFacts(range, rows, collections, side && sideLabel(side))}
                    from="the numbers above"
                    intro="AI can say where people stop and which step is most worth a look, from these numbers only."
                  />
                </div>
              </div>
            )}
          </Panel>
          <SideSteps range={range} />
          <Panel title="Collections that pulled people in" icon={LayoutGrid} description="Visits that opened each collection or the shop page, most first.">
            <RankBars
              rows={funnel.data ? collections.map((c) => ({ key: c.slug, label: c.name, value: c.visits })) : undefined}
              label="Visits per collection"
              empty="No collection was looked at in these days."
            />
          </Panel>
          <Panel title="By collection" icon={Rows3} className="[&>div]:p-0">
            {!funnel.data ? (
              <EntityTableSkeleton columns={4} rows={4} />
            ) : collections.length === 0 ? (
              <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">No collection was looked at in these days.</p>
            ) : (
              <EntityTable
                label="Collections"
                columns={columns}
                rows={collections}
                rowKey={(c) => c.slug}
                renderCard={(c) => (
                  <div className="grid gap-1.5">
                    <span className="font-medium text-foreground">{c.name}</span>
                    <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground tabular-nums">
                      <span>{c.visits.toLocaleString("en-IN")} visits</span>
                      <span>{c.products.toLocaleString("en-IN")} products opened</span>
                      <span>{c.sizes.toLocaleString("en-IN")} sizes chosen</span>
                    </span>
                  </div>
                )}
              />
            )}
          </Panel>
        </div>
      )}
    </>
  );
}
