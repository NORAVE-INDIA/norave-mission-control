"use client";

import { Map as MapIcon, MapPinned, Search, Upload } from "lucide-react";
import Link from "next/link";
import { memo, useMemo, useState } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { SwipeRow } from "@/components/shared/swipe-row";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { Badge } from "@/components/ui/badge";
import { DownloadMenu } from "@/components/shared/download-menu";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";
import { useSession } from "@/features/auth/components/session-provider";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useDownloadLeads, useLeads, useLeadsSummary } from "../api/hooks";
import { LEAD_STATUSES, type Lead } from "../api/schemas";
import { followUpText, kindLabel, statusLabel } from "../lib/contact";
import { FindPlacesSheet } from "./find-places-sheet";
import { ImportCsvDialog } from "./import-csv-dialog";
import { LeadAddress } from "./lead-address";
import { LeadSheet } from "./lead-sheet";
import { MapsSearchSheet } from "./maps-search-sheet";

const BUTTON = "h-11 px-4 sm:h-9";

const StatusBadge = memo(function StatusBadge({ status }: { status: string }) {
  return (
    <Badge variant={status === "partner" ? "default" : "outline"} className={cn(status === "not_interested" && "text-muted-foreground")}>
      {statusLabel(status)}
    </Badge>
  );
});

function Name({ lead }: { lead: Lead }) {
  return (
    <span className="grid min-w-0">
      <span className="font-medium text-foreground">{lead.name}</span>
      <span className="truncate text-xs text-muted-foreground">{[kindLabel(lead.kind), lead.category].filter(Boolean).join(", ")}</span>
    </span>
  );
}

/** The Leads page: shops and makers to call or visit, found on Google or imported, and where each one stands. */
export function LeadsView() {
  const { can } = useSession();
  const canManage = can("leads.manage");
  const { params, page, size, go } = useListParams();
  const status = LEAD_STATUSES.some((s) => s.value === params.get("status")) ? (params.get("status") ?? "") : "";
  const q = params.get("q") ?? "";
  const list = useLeads(q, status, "", page, size);
  const summary = useLeadsSummary();
  const download = useDownloadLeads();
  const [finding, setFinding] = useState(false);
  const [mapping, setMapping] = useState(false);
  const [importing, setImporting] = useState(false);
  const [open, setOpen] = useState<Lead | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const columns = useMemo<Column<Lead>[]>(
    () => [
      {
        id: "name",
        header: "Name",
        // A button, so a keyboard can open the lead too; the row opens it with the mouse.
        cell: (r) => (
          <button type="button" onClick={() => setOpen(r)} className="text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
            <Name lead={r} />
          </button>
        ),
      },
      { id: "address", header: "Address", className: "min-w-[14rem] max-w-[28rem]", cell: (r) => <LeadAddress address={r.address} city={r.city} className="text-sm" /> },
      { id: "phone", header: "Phone", className: "whitespace-nowrap tabular-nums", cell: (r) => <span className="text-sm">{r.phone || "None"}</span> },
      { id: "status", header: "Where it stands", cell: (r) => <StatusBadge status={r.status} /> },
      { id: "follow", header: "Follow up", cell: (r) => <span className="text-sm tabular-nums">{followUpText(r.next_follow_up)}</span> },
    ],
    [],
  );

  const connected = summary.data?.connected === true;
  const scraper = summary.data?.scraper === true;
  const counts = summary.data?.by_status ?? {};

  return (
    <>
      <PageHeader
        title="Leads"
        description="Shops and makers worth a call or a visit, and where each one stands."
        action={
          <div className="flex flex-wrap gap-2">
            {canManage ? (
              <>
                {scraper ? (
                  <Button className={BUTTON} onClick={() => setMapping(true)}>
                    <MapIcon aria-hidden /> Search Google Maps
                  </Button>
                ) : null}
                <Button variant={scraper ? "outline" : "default"} className={BUTTON} onClick={() => setFinding(true)} disabled={!connected}>
                  <Search aria-hidden /> Find places
                </Button>
                <Button variant="outline" className={BUTTON} onClick={() => setImporting(true)}>
                  <Upload aria-hidden /> Import CSV
                </Button>
              </>
            ) : null}
            <DownloadMenu label="Download leads" pending={download.isPending} className={BUTTON} onPick={(format) => download.mutate(format)} />
          </div>
        }
      />
      <div className="mb-4 grid gap-1 text-sm" aria-live="polite">
        {notice ? <p className="text-foreground">{notice}</p> : null}
        {download.error ? <p role="alert" className="text-danger">{errorMessage(download.error)}</p> : null}
        {summary.data && !connected && canManage ? (
          <p className="text-muted-foreground">
            {scraper ? "Search Google Maps runs on this Mac. " : ""}Find places needs a Google Places key. Add it in{" "}
            <Link href="/integrations" className="text-foreground underline underline-offset-4">
              Integrations
            </Link>
            . A CSV can be imported without it.
          </p>
        ) : null}
      </div>
      <div className="mb-4 grid min-w-0 grid-cols-1 gap-3">
        <SwipeRow watch={`${status}:${summary.data !== undefined}`}>
        <Tabs value={status} onValueChange={(v) => go({ status: v, page: "" })} className="shrink-0">
          <TabsList aria-label="Leads by where they stand" className="w-max">
            <TabsTab value="">All {summary.data ? summary.data.total : ""}</TabsTab>
            {LEAD_STATUSES.map((s) => (
              <TabsTab key={s.value} value={s.value}>
                {s.label} {counts[s.value] ?? ""}
              </TabsTab>
            ))}
          </TabsList>
        </Tabs>
        </SwipeRow>
        <DebouncedSearch value={q} onCommit={(v) => go({ q: v, page: "" })} label="Search leads by name, category, area, address or city" placeholder="Search name, category, area or city" className="sm:max-w-sm" />
      </div>
      {list.isPending ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={5} />
        </div>
      ) : list.error ? (
        <LoadFailed icon={MapPinned} title="The leads did not load" error={list.error} onRetry={() => void list.refetch()} />
      ) : list.data.items.length === 0 ? (
        <EmptyState
          icon={MapPinned}
          title={q || status ? "No lead matches" : "No leads yet"}
          text={q || status ? "Try other words or another tab." : "Find places on Google or import a CSV of shops and makers."}
          action={
            q || status ? (
              <Button variant="outline" className={BUTTON} onClick={() => go({ q: "", status: "", page: "" })}>
                Show every lead
              </Button>
            ) : canManage ? (
              <Button className={BUTTON} onClick={() => (scraper ? setMapping(true) : connected ? setFinding(true) : setImporting(true))}>{scraper ? "Search Google Maps" : connected ? "Find places" : "Import CSV"}</Button>
            ) : undefined
          }
        />
      ) : (
        <>
          <EntityTable
            label="Leads"
            columns={columns}
            rows={list.data.items}
            rowKey={(r) => r.id}
            onRowClick={setOpen}
            renderCard={(r) => (
              // The whole card opens the lead: on a phone it is the only way in.
              <button type="button" onClick={() => setOpen(r)} className="grid w-full gap-2 text-left">
                <Name lead={r} />
                <LeadAddress address={r.address} city={r.city} className="text-sm text-muted-foreground" />
                <span className="text-sm tabular-nums text-muted-foreground">{r.phone || "No phone listed"}</span>
                <span className="flex flex-wrap items-center gap-2">
                  <StatusBadge status={r.status} />
                  {r.next_follow_up ? <span className="text-xs text-muted-foreground">Follow up {followUpText(r.next_follow_up)}</span> : null}
                </span>
              </button>
            )}
          />
          <Pagination page={page} size={size} total={list.data.total} onPageChange={(p) => go({ page: String(p) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </>
      )}
      <FindPlacesSheet open={finding} onOpenChange={setFinding} onSaved={setNotice} />
      <MapsSearchSheet open={mapping} onOpenChange={setMapping} onSaved={setNotice} />
      <ImportCsvDialog open={importing} onOpenChange={setImporting} onDone={setNotice} />
      <LeadSheet lead={open} canManage={canManage} onClose={(text) => { setOpen(null); if (text) setNotice(text); }} />
    </>
  );
}
