"use client";

import { useMemo } from "react";
import { CalendarClock, ChartColumn, Compass, Eye } from "lucide-react";

import { DAY_NAMES, HourHeatmap, hourName } from "@/components/charts/hour-heatmap";
import { Panel } from "@/components/shared/panel";

import { useAudience, useDays, useHeat } from "../api/hooks";
import type { DemandProduct } from "../api/schemas";
import { busiest, heatRows } from "../lib/charts";
import { countOf, isThin, sellStateLabel, thinNote } from "../lib/demand";
import { sourceLabel, type Range } from "../lib/visits";
import { DaysChart } from "./charts/days-chart";
import { RankBars } from "./charts/rank-bars";
import { ShareDonut } from "./charts/share-donut";

type DemandChartsProps = {
  range: Range;
  products: DemandProduct[] | undefined;
  threshold: number;
};

/** The top of the Demand board: the days, the pieces people open most, where they come from and when. */
export function DemandCharts({ range, products, threshold }: DemandChartsProps) {
  const days = useDays(range.from, range.to);
  const sources = useAudience(range.from, range.to, "source");
  const heat = useHeat(range.from, range.to);

  const top = useMemo(
    () =>
      products
        ?.filter((p) => p.visits > 0)
        .sort((a, b) => b.visits - a.visits || a.name.localeCompare(b.name))
        .map((p) => ({ key: p.id, label: p.name, note: sellStateLabel(p.sell_state), value: p.visits, thin: isThin(p.visits, threshold) })),
    [products, threshold],
  );
  const shares = useMemo(
    () => sources.data?.rows.map((r) => ({ key: r.key, label: r.label || sourceLabel(r.key), value: r.visits })),
    [sources.data],
  );
  const rows = useMemo(() => (heat.data ? heatRows(heat.data.cells) : undefined), [heat.data]);
  const peak = rows ? busiest(rows) : null;
  const anyThin = top?.some((r) => r.thin) ?? false;

  return (
    <div className="grid gap-6">
      <Panel title="Visits and list joins per day" icon={ChartColumn} description="Every day of the range, quiet days at zero.">
        <DaysChart days={days.data?.days} series={["visits", "joins"]} label="Visits and list joins per day" />
      </Panel>
      <div className="grid gap-6 lg:grid-cols-2">
        <Panel title="Pieces opened most" icon={Eye} description="Visits that opened each product, most first.">
          <RankBars rows={top} label="Pieces opened most" empty="Nobody opened a product in these days." />
          {anyThin ? <p className="mt-4 text-xs text-muted-foreground">{thinNote(threshold)}</p> : null}
        </Panel>
        <Panel title="Where they come from" icon={Compass} description="Visits by source.">
          <ShareDonut rows={shares} total="Visits" label="Visits by source" empty="No visits in these days." />
        </Panel>
      </div>
      <Panel
        title="When people come" icon={CalendarClock}
        description={
          peak ? `Busiest: ${DAY_NAMES[peak.weekday]} around ${hourName(peak.hour)}, ${countOf(peak.visits, "visit", "visits")}.` : "Visits by day of the week and hour, in IST."
        }
      >
        <HourHeatmap rows={rows} unit="visits" label="Visits by day of the week and hour" />
      </Panel>
    </div>
  );
}
