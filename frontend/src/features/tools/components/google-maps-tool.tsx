"use client";

import { MapPinned } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useLeadsSummary } from "@/features/leads/api/hooks";
import { MapsSearchSheet } from "@/features/leads/components/maps-search-sheet";
import { errorMessage } from "@/lib/api/client";

import { ToolCard } from "./tool-card";

/** Another entry to Leads' scraper, with the same server-reported availability and save flow. */
export function GoogleMapsTool() {
  const summary = useLeadsSummary();
  const [open, setOpen] = useState(false);
  const [notice, setNotice] = useState("");

  if (summary.isPending) {
    return (
      <div id="google-maps" aria-busy aria-label="Loading Google Maps scraper" className="grid scroll-mt-20 gap-6 border border-border p-5 sm:p-6">
        <Skeleton className="size-16" />
        <Skeleton className="h-5 w-[55%]" />
        <div className="grid gap-2"><Skeleton className="h-4 w-[70%]" /><Skeleton className="h-4 w-[48%]" /></div>
        <Skeleton className="h-4 w-[65%]" />
      </div>
    );
  }

  // A background refetch failure must not close an open sheet or discard its selection.
  const available = summary.data?.scraper === true;
  return (
    <div id="google-maps" className="flex min-w-0 scroll-mt-20 flex-col gap-3">
      <ToolCard
        id="google-maps-tool"
        title="Google Maps scraper"
        description={available ? "Find shops and suppliers on Google Maps, then save useful results to Leads." : summary.error ? "We could not check whether this tool is ready. Try again below." : "This tool is not available here. Open Leads to manage shops and suppliers."}
        icon={MapPinned}
        onClick={() => setOpen(true)}
        disabled={!available}
        actionLabel={available ? "Open tool" : "Unavailable here"}
      />
      {summary.error ? (
        <div className="grid gap-2">
          <p role="alert" className="text-sm text-danger">{errorMessage(summary.error)}</p>
          <Button variant="outline" className="min-h-11 justify-self-start" disabled={summary.isFetching} onClick={() => void summary.refetch()}>{summary.isFetching ? "Trying" : "Try again"}</Button>
        </div>
      ) : !available || notice ? (
        <p role="status" className="text-sm text-muted-foreground">
          {notice ? `${notice} ` : null}<Link href="/leads" className="text-foreground underline underline-offset-4">Open Leads</Link>
        </p>
      ) : null}
      {available ? <MapsSearchSheet open={open} onOpenChange={setOpen} onSaved={setNotice} /> : null}
    </div>
  );
}
