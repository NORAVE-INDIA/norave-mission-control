"use client";

import { Eye, ListPlus, MousePointerClick, Users } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { PillGroup } from "@/components/shared/pill-group";
import { useListParams } from "@/features/amazon/lib/use-list-params";

import { useDemand } from "../api/hooks";
import { DEMAND_RANGES, pillOf, pillRange } from "../lib/demand";
import { parseRange, type Range } from "../lib/visits";
import { DateRangeField } from "./date-range-field";
import { AudiencePanel } from "./demand-audience";
import { DemandCharts } from "./demand-charts";
import { CollectionsPanel, OptionsPanel, ProductsPanel } from "./demand-tables";
import { FiltersPanel } from "./demand-filters";
import { RangeFailed } from "./range-failed";
import { StatStrip } from "./stat-strip";

// New days start every ranked list on its first page.
const FIRST_PAGES = { cpage: "", ppage: "", opage: "" };

type Totals = { visits: number; product_visits: number; joins: number };

function TotalsStrip({ totals, range }: { totals: Totals | undefined; range: Range }) {
  return (
    <StatStrip
      items={[
        { label: "Visits", icon: MousePointerClick, value: totals?.visits, href: `/visitors?from=${range.from}&to=${range.to}` },
        { label: "Opened a product", icon: Eye, value: totals?.product_visits },
        { label: "Joined a list", icon: ListPlus, value: totals?.joins },
      ]}
    />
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
      <PageHeader title="Demand" description="Who the audience is and what they want. Pick up to 6 months." />
      <div className="mb-6 flex flex-wrap items-end gap-x-6 gap-y-3">
        <PillGroup
          label="Days"
          options={DEMAND_RANGES}
          value={pillOf(range)}
          onChange={(v) => {
            const p = DEMAND_RANGES.find((d) => d.value === v);
            if (p) go({ ...pillRange(p.days), ...FIRST_PAGES });
          }}
        />
        <DateRangeField value={range} onChange={(r) => go({ from: r.from, to: r.to, ...FIRST_PAGES })} />
      </div>
      {/* A refused range or a failed load shows only its message, never panels left loading. */}
      {demand.error && !data ? (
        <RangeFailed icon={Users} title="Demand did not load" error={demand.error} onRetry={() => void demand.refetch()} onReset={() => go({ from: "", to: "", ...FIRST_PAGES })} />
      ) : (
        <div className="grid gap-6">
          <TotalsStrip totals={data?.totals} range={range} />
          <DemandCharts range={range} products={data?.products} threshold={threshold} />
          <CollectionsPanel rows={data?.collections} threshold={threshold} />
          <ProductsPanel rows={data?.products} threshold={threshold} />
          <OptionsPanel rows={data?.options} />
          <FiltersPanel rows={data?.filters} />
          <AudiencePanel range={range} threshold={threshold} />
        </div>
      )}
    </>
  );
}
