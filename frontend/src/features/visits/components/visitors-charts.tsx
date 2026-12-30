"use client";

import { useMemo } from "react";
import { ChartColumn } from "lucide-react";

import { Panel } from "@/components/shared/panel";

import { useAudience, useDays } from "../api/hooks";
import type { AudienceRow } from "../api/schemas";
import type { Share } from "../lib/charts";
import { deviceLabel, rangeError, sourceLabel, type Range } from "../lib/visits";
import { DaysChart } from "./charts/days-chart";
import { ShareDonut } from "./charts/share-donut";
import { SidesPanel } from "./sides-panel";

/** Audience rows as donut shares, named the way the Visitors filters name them. */
function sharesOf(rows: AudienceRow[] | undefined, name: (key: string) => string): Share[] | undefined {
  return rows?.map((r) => ({ key: r.key || "none", label: r.key ? name(r.key) : r.label, value: r.visits }));
}

function SplitPanel({ title, range, by, name }: { title: string; range: Range; by: "source" | "device"; name: (key: string) => string }) {
  const audience = useAudience(range.from, range.to, by);
  const rows = audience.data?.by === by ? audience.data.rows : undefined;
  const shares = useMemo(() => sharesOf(rows, name), [rows, name]);
  return (
    <Panel title={title}>
      {audience.error && !rows ? (
        <p role="alert" className="py-6 text-sm text-danger">{rangeError(audience.error)}</p>
      ) : (
        <ShareDonut rows={shares} total="Visits" label={`Visits ${title.toLowerCase()}`} empty="No visits in these days." />
      )}
    </Panel>
  );
}

/** The top of the Visitors page: visits per day for the chosen days, the men's and the women's side, then where they came from and on what device. */
export function VisitorsCharts({ range }: { range: Range }) {
  const days = useDays(range.from, range.to);
  return (
    <div className="mb-6 grid gap-4 sm:gap-6">
      <Panel title="Visits per day" icon={ChartColumn} description="Every visit, and those that opened a product. Days are in IST.">
        {days.error && !days.data ? (
          <p role="alert" className="py-6 text-sm text-danger">{rangeError(days.error)}</p>
        ) : (
          <DaysChart days={days.data?.days} series={["visits", "product_visits"]} label="Visits per day" />
        )}
      </Panel>
      <SidesPanel range={range} />
      <div className="grid gap-4 sm:gap-6 lg:grid-cols-2">
        <SplitPanel title="By source" range={range} by="source" name={sourceLabel} />
        <SplitPanel title="By device" range={range} by="device" name={deviceLabel} />
      </div>
    </div>
  );
}
