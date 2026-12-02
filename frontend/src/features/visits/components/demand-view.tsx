"use client";

import { PageHeader } from "@/components/shared/page-header";
import { PillGroup } from "@/components/shared/pill-group";
import { useListParams } from "@/features/amazon/lib/use-list-params";

import { useDemand } from "../api/hooks";
import { DEMAND_RANGES, pillOf, pillRange } from "../lib/demand";
import { parseRange, rangeError } from "../lib/visits";
import { DateRangeField } from "./date-range-field";
import { AudiencePanel } from "./demand-audience";
import { DemandCharts } from "./demand-charts";
import { CollectionsPanel, OptionsPanel, ProductsPanel } from "./demand-tables";
import { StatStrip } from "./stat-strip";

// New days start every ranked list on its first page.
const FIRST_PAGES = { cpage: "", ppage: "", opage: "" };

type Totals = { visits: number; product_visits: number; joins: number };

function TotalsStrip({ totals }: { totals: Totals | undefined }) {
  return (
    <StatStrip
      items={[
        { label: "Visits", value: totals?.visits },
        { label: "Opened a product", value: totals?.product_visits },
        { label: "Joined a list", value: totals?.joins },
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
