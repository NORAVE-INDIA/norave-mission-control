"use client";

import { FastForward, MonitorSmartphone, PartyPopper, SearchCheck, Users } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { FilterChips } from "@/components/shared/filter-chips";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { Reveal } from "@/components/shared/reveal";
import { Button } from "@/components/ui/button";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { formatClock, formatDateIst } from "@/lib/format";

import { useVisits } from "../api/hooks";
import type { Visit } from "../api/schemas";
import { DEEDS, DEVICES, lengthText, parseRange, pickOf, placeText, SIDES, SOURCES, visitsQuery } from "../lib/visits";
import { DateRangeField } from "./date-range-field";
import { RangeFailed } from "./range-failed";
import { DEVICE_ICONS, DeviceMark, PageCell, PlaceMark, ReturningMark, SIDE_CHIPS, SourceCell, sourceIcon, VisitCard } from "./visit-parts";
import { VisitSheet } from "./visit-sheet";
import { VisitorsCharts } from "./visitors-charts";

function When({ visit }: { visit: Visit }) {
  const d = new Date(visit.started_at);
  return (
    <span className="grid">
      <span className="whitespace-nowrap text-sm tabular-nums">{formatClock(d)}</span>
      <span className="whitespace-nowrap text-xs text-muted-foreground">{formatDateIst(d)}</span>
    </span>
  );
}

/** The Visitors page: every visit in the days chosen, filtered by where from, which device and which side of the store. */
const SOURCE_CHIPS = SOURCES.map((o) => ({ ...o, icon: sourceIcon(o.value) }));
const DEVICE_CHIPS = DEVICES.map((o) => ({ ...o, icon: DEVICE_ICONS[o.value] }));

const DEED_ICONS = { midnight_seen: PartyPopper, midnight_skipped: FastForward } as const;
const DEED_CHIPS = DEEDS.map((o) => ({ ...o, icon: DEED_ICONS[o.value] }));

export function VisitorsView() {
  const { params, page, size, go } = useListParams();
  const range = parseRange(params);
  const source = pickOf(params.get("source"), SOURCES);
  const device = pickOf(params.get("device"), DEVICES);
  const side = pickOf(params.get("side"), SIDES);
  const did = pickOf(params.get("did"), DEEDS);
  const list = useVisits(visitsQuery({ ...range, source, device, side, did, page, size }));
  const [open, setOpen] = useState<string | null>(null);

  const columns = useMemo<Column<Visit>[]>(
    () => [
      {
        id: "when",
        header: "When",
        cell: (v) => (
          <span className="grid gap-1">
            <When visit={v} />
            {v.returning_visitor ? <ReturningMark /> : null}
          </span>
        ),
      },
      { id: "source", header: "Came from", className: "min-w-44", cell: (v) => <SourceCell visit={v} /> },
      { id: "place", header: "Place", cell: (v) => <PlaceMark place={placeText(v)} className="text-sm" /> },
      { id: "device", header: "Device", cell: (v) => <DeviceMark device={v.device} className="text-sm" /> },
      { id: "first", header: "First page", className: "max-w-[14rem]", cell: (v) => <PageCell page={v.landing_path} side={v.side} /> },
      { id: "pages", header: "Pages", className: "tabular-nums", cell: (v) => <span className="text-sm">{v.pages}</span> },
      { id: "length", header: "Length", className: "whitespace-nowrap tabular-nums", cell: (v) => <span className="text-sm">{lengthText(v.seconds)}</span> },
    ],
    [],
  );

  const filtered = Boolean(source || device || side || did);
  return (
    <>
      <PageHeader title="Visitors" description="Every visit to the store. Open one to see what the person did." />
      <div className="mb-6 min-w-0">
        <DateRangeField value={range} onChange={(r) => go({ from: r.from, to: r.to, page: "" })} />
      </div>
      <VisitorsCharts range={range} />
      <div id="visits" className="mb-4 grid min-w-0 scroll-mt-20 gap-4">
        <FilterChips label="Where they came from" allLabel="Any source" options={SOURCE_CHIPS} value={source} onChange={(v) => go({ source: v, page: "" })} />
        <Reveal show={source === "google"}>
          <Link href={`/google-search?from=${range.from}&to=${range.to}`} className="inline-flex min-h-11 items-center gap-1.5 text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-0">
            <SearchCheck aria-hidden className="size-4 shrink-0" strokeWidth={1.5} />
            See what they typed into Google
          </Link>
        </Reveal>
        <FilterChips label="Which device" allLabel="Any device" allIcon={MonitorSmartphone} options={DEVICE_CHIPS} value={device} onChange={(v) => go({ device: v, page: "" })} />
        <FilterChips label="Which side they opened" allLabel="Any side" options={SIDE_CHIPS} value={side} onChange={(v) => go({ side: v, page: "" })} />
        {/* Only while the season's result has narrowed the list, so it is not in the way the rest of the year. */}
        <Reveal show={did !== ""}>
          <FilterChips label="What they did" allLabel="Anything" options={DEED_CHIPS} value={did} onChange={(v) => go({ did: v, page: "" })} />
        </Reveal>
      </div>
      {list.isPending ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={7} wide />
        </div>
      ) : list.error ? (
        <RangeFailed icon={Users} title="The visits did not load" error={list.error} onRetry={() => void list.refetch()} onReset={() => go({ from: "", to: "", page: "" })} />
      ) : list.data.visits.length === 0 ? (
        <div className="border border-border">
          <EmptyState
            icon={Users}
            title={filtered ? "No visit matches" : "No visits in these days"}
            text={filtered ? did ? "Nobody did this in these days. Try other days, or every visit." : "Try another source, device or side, or other days." : "Pick other days, or share the store and check back."}
            action={
              filtered ? (
                <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ source: "", device: "", side: "", did: "", page: "" })}>
                  Show every visit
                </Button>
              ) : undefined
            }
          />
        </div>
      ) : (
        <div className="border border-border">
          <EntityTable
            wide
            label="Visits"
            columns={columns}
            rows={list.data.visits}
            rowKey={(v) => v.id}
            onRowClick={(v) => setOpen(v.id)}
            renderCard={(v) => (
              <button type="button" onClick={() => setOpen(v.id)} className="block w-full text-left">
                <VisitCard visit={v} page={v.landing_path} heading={<When visit={v} />} />
              </button>
            )}
          />
          <Pagination page={page} size={size} total={list.data.total} onPageChange={(p) => go({ page: String(p) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </div>
      )}
      <VisitSheet id={open} onClose={() => setOpen(null)} />
    </>
  );
}
