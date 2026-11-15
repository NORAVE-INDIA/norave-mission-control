"use client";

import { PageHeader } from "@/components/shared/page-header";
import { PillGroup } from "@/components/shared/pill-group";
import { Skeleton } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";

import { useDemand } from "../api/hooks";
import { DEMAND_RANGES, pillOf, pillRange } from "../lib/demand";
import { parseRange, rangeError } from "../lib/visits";
import { CountUp } from "./count-up";
import { DateRangeField } from "./date-range-field";
import { AudiencePanel } from "./demand-audience";
import { DemandCharts } from "./demand-charts";
import { CollectionsPanel, OptionsPanel, ProductsPanel } from "./demand-tables";

type Totals = { visits: number; product_visits: number; joins: number };

function TotalsStrip({ totals }: { totals: Totals | undefined }) {
  const items = [
    { label: "Visits", value: totals?.visits },
    { label: "Opened a product", value: totals?.product_visits },
    { label: "Joined a list", value: totals?.joins },
  ];
  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 sm:gap-4">
      {items.map((t) => (
        <div key={t.label} className="flex min-w-0 flex-col gap-3 border border-border bg-background p-4 sm:p-5">
          <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">{t.label}</p>
          {t.value === undefined ? <Skeleton className="h-7 w-20" /> : <CountUp value={t.value} className="font-display text-3xl leading-none text-foreground tabular-nums" />}
        </div>
      ))}
    </div>
  );
}

/** The Demand page: who the audience is and what they want, for the chosen days. Read only. */
export function DemandView() {
  const { params, go } = useListParams();
  const range = parseRange(params);
  const demand = useDemand(range.from, range.to);
  const data = demand.data;
  const threshold = data?.threshold ?? 100;

  return (
    <>
      <PageHeader title="Demand" description="Who the audience is and what they want. Pick up to 90 days." />
      <div className="mb-6 flex flex-wrap items-end gap-x-6 gap-y-3">
        <PillGroup
          label="Days"
          options={DEMAND_RANGES}
          value={pillOf(range)}
          onChange={(v) => {
            const p = DEMAND_RANGES.find((d) => d.value === v);
            if (p) go(pillRange(p.days));
          }}
        />
        <DateRangeField value={range} onChange={(r) => go({ from: r.from, to: r.to })} />
      </div>
      {demand.error ? <p role="alert" className="mb-6 text-sm text-danger">{rangeError(demand.error)}</p> : null}
      {/* A refused range shows only its message, never panels left loading. */}
      {demand.error ? null : (
        <div className="grid gap-6">
          <TotalsStrip totals={data?.totals} />
          <DemandCharts range={range} products={data?.products} threshold={threshold} />
          <CollectionsPanel rows={data?.collections} threshold={threshold} />
          <ProductsPanel rows={data?.products} threshold={threshold} />
          <OptionsPanel rows={data?.options} />
          <AudiencePanel range={range} threshold={threshold} />
        </div>
      )}
    </>
  );
}
