"use client";

import { Activity, Radio } from "lucide-react";
import { useMemo, useState } from "react";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";
import { Panel } from "@/components/shared/panel";

import { useLive } from "../api/hooks";
import type { Visit } from "../api/schemas";
import { deviceLabel, lengthText, nowText, pagesText, placeText } from "../lib/visits";
import { LiveFeed, LiveFeedSkeleton } from "./live-feed";
import { LiveMinutes } from "./live-minutes";
import { TeamLinkCard } from "./team-link-card";
import { SourceCell, VisitCard } from "./visit-parts";
import { VisitSheet } from "./visit-sheet";

/** The Live page: who is on the store now, what they just did, and the link that leaves a team device out. */
export function LiveView() {
  const live = useLive();
  const [open, setOpen] = useState<string | null>(null);

  const columns = useMemo<Column<Visit>[]>(
    () => [
      { id: "source", header: "Came from", cell: (v) => <SourceCell visit={v} /> },
      { id: "place", header: "Place", cell: (v) => <span className="text-sm">{placeText(v)}</span> },
      { id: "device", header: "Device", cell: (v) => <span className="text-sm">{deviceLabel(v.device)}</span> },
      { id: "page", header: "Looking at", className: "max-w-[16rem]", cell: (v) => <span className="block truncate text-sm">{v.last_path || "/"}</span> },
      { id: "pages", header: "Pages", className: "whitespace-nowrap tabular-nums", cell: (v) => <span className="text-sm">{v.pages}</span> },
      { id: "time", header: "On the store", className: "whitespace-nowrap tabular-nums", cell: (v) => <span className="text-sm">{lengthText(v.seconds)}</span> },
    ],
    [],
  );

  return (
    <>
      <PageHeader title="Live" description="Who is on the store right now, what they are doing and what happens to the orders. This page updates by itself." />
      <div className="mb-6 grid grid-cols-1 gap-3 sm:gap-4 lg:grid-cols-3">
        {live.data ? <KpiTile label="On the store now" icon={Radio} value={String(live.data.now)} hint={nowText(live.data.now)} href="#on-the-store" /> : <KpiTileSkeleton />}
        <LiveMinutes className="lg:col-span-2" />
      </div>
      {live.error && !live.data ? (
        <div className="mb-6">
          <LoadFailed icon={Radio} title="Live did not load" error={live.error} onRetry={() => void live.refetch()} />
        </div>
      ) : null}
      <div className="grid gap-6">
        <Panel id="on-the-store" title="On the store" icon={Radio} description="Everyone with the store open in the last few minutes." className="scroll-mt-20 [&>div]:p-0">
          {!live.data ? (
            <EntityTableSkeleton columns={6} rows={4} />
          ) : live.data.visits.length === 0 ? (
            <EmptyState icon={Radio} title="Nobody is on the store" text="When someone opens the store they show up here within a few seconds." />
          ) : (
            <EntityTable
              label="People on the store now"
              columns={columns}
              rows={live.data.visits}
              rowKey={(v) => v.id}
              onRowClick={(v) => setOpen(v.id)}
              renderCard={(v) => (
                <button type="button" onClick={() => setOpen(v.id)} className="block w-full text-left">
                  <VisitCard visit={v} page={v.last_path} heading={<span className="text-xs text-muted-foreground">{pagesText(v.pages)} so far</span>} />
                </button>
              )}
            />
          )}
        </Panel>
        <Panel title="What people just did" icon={Activity} description="Shoppers on the store and every order paid, packed, dispatched or delivered in the last hour." className="[&>div]:p-0">
          {live.data ? <LiveFeed feed={live.data.feed} /> : <LiveFeedSkeleton />}
        </Panel>
        <TeamLinkCard />
      </div>
      <VisitSheet id={open} onClose={() => setOpen(null)} />
    </>
  );
}
