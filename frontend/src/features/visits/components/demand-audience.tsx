"use client";

import { useMemo, useState } from "react";
import { Users } from "lucide-react";

import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Panel } from "@/components/shared/panel";
import { PillGroup } from "@/components/shared/pill-group";

import { useAudience } from "../api/hooks";
import type { AudienceRow } from "../api/schemas";
import { AUDIENCE_BY, audienceEmptyText, countOf, countText, hourText, isThin, type AudienceBy } from "../lib/demand";
import { deviceLabel, rangeError, sourceLabel, type Range } from "../lib/visits";
import { NameCell, Num, ThinNote } from "./demand-parts";

/** The words for a row's label, by which split it is in. */
function rowLabel(by: AudienceBy, r: AudienceRow): string {
  if (by === "hour") return hourText(r.key, r.label);
  if (by === "source") return sourceLabel(r.label || r.key);
  if (by === "device") return deviceLabel(r.label || r.key);
  return r.label || "Not known";
}

const HEADERS: Record<AudienceBy, string> = { source: "Source", campaign: "Campaign", city: "City", device: "Device", side: "Side", hour: "Hour", weekday: "Day" };

export function AudiencePanel({ range, threshold }: { range: Range; threshold: number }) {
  const [by, setBy] = useState<AudienceBy>("source");
  const audience = useAudience(range.from, range.to, by);
  const limit = audience.data?.threshold ?? threshold;
  const rows = audience.data?.by === by ? audience.data.rows : undefined;
  const columns = useMemo<Column<AudienceRow>[]>(() => {
    const thin = (r: AudienceRow) => isThin(r.visits, limit);
    return [
      { id: "label", header: HEADERS[by], cell: (r) => <NameCell name={rowLabel(by, r)} thin={thin(r)} /> },
      { id: "visits", header: "Visits", cell: (r) => <Num value={r.visits} thin={thin(r)} /> },
      { id: "product_visits", header: "Opened a product", cell: (r) => <Num value={r.product_visits} thin={thin(r)} /> },
      { id: "joins", header: "Joined a list", cell: (r) => <Num value={r.joins} thin={thin(r)} /> },
      { id: "top", header: "Opened most", cell: (r) => <span className="text-sm text-muted-foreground">{r.top_product ? r.top_product.name : "None yet"}</span> },
    ];
  }, [by, limit]);
  return (
    <Panel title="Audience" icon={Users} description="The same visits, split by who they are and when they came." className="[&>div]:p-0">
      <div className="border-b border-border px-4 py-3 sm:px-5">
        <PillGroup label="Split by" options={AUDIENCE_BY} value={by} onChange={(v) => setBy(v as AudienceBy)} />
      </div>
      {audience.error ? (
        <p role="alert" className="px-4 py-6 text-sm text-danger sm:px-5">{rangeError(audience.error)}</p>
      ) : !rows ? (
        <EntityTableSkeleton columns={5} rows={5} />
      ) : rows.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">{audienceEmptyText(by)}</p>
      ) : (
        <>
          <EntityTable
            label={`Audience by ${HEADERS[by].toLowerCase()}`}
            columns={columns}
            rows={rows}
            rowKey={(r) => r.key}
            renderCard={(r) => (
              <div className="grid gap-1.5">
                <NameCell name={rowLabel(by, r)} thin={isThin(r.visits, limit)} />
                <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm tabular-nums text-muted-foreground">
                  <span>{countOf(r.visits, "visit", "visits")}</span>
                  <span>{countText(r.product_visits)} opened a product</span>
                  <span>{countText(r.joins)} joined a list</span>
                </span>
                {r.top_product ? <span className="text-xs text-muted-foreground">Opened most: {r.top_product.name}</span> : null}
              </div>
            )}
          />
          <ThinNote rows={rows} threshold={limit} />
        </>
      )}
    </Panel>
  );
}
