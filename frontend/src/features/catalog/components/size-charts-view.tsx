"use client";

import { Plus } from "lucide-react";
import { useState } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { cn } from "@/lib/utils";

import { useSizeCharts } from "../api/size-charts";
import { BLANK_CHART, type ChartDraft, STARTING_CHARTS } from "../lib/size-chart";
import { SizeChartCard } from "./size-chart-card";

const STARTS: readonly { label: string; draft: ChartDraft }[] = [
  { label: "Hats by head size", draft: STARTING_CHARTS.hats },
  { label: "Boots by UK size", draft: STARTING_CHARTS.boots },
  { label: "Belts by waist", draft: STARTING_CHARTS.belts },
  { label: "A blank chart", draft: BLANK_CHART },
];

/**
 * Products, Size charts (Phase 4, step 4a): tables built once and linked to many products, which show them beside the
 * size picker on the store. A change is live when saved. Owners, admins and editors change them; everyone else reads.
 */
export function SizeChartsView() {
  const { can } = useSession();
  const editable = can("catalog.manage");
  const { data, isPending, error } = useSizeCharts();
  // A new chart started from a table; its key makes a fresh card each time.
  const [fresh, setFresh] = useState<{ key: number; draft: ChartDraft } | null>(null);
  return (
    <>
      <PageHeader
        title="Size charts"
        description="Build a chart once and link it to products in their Size and fit part. Shoppers open it from the size picker."
        action={editable ? <NewChartMenu onPick={(draft) => setFresh({ key: Date.now(), draft })} /> : null}
      />
      {!editable ? <p className="mb-4 text-sm text-muted-foreground">Only owners, admins and editors change size charts.</p> : null}
      {error ? (
        <p role="alert" className="text-sm text-danger">
          The size charts could not load. Please try again.
        </p>
      ) : isPending ? (
        <SizeChartsSkeleton />
      ) : (
        <div className="grid gap-4">
          {fresh ? <SizeChartCard key={fresh.key} start={fresh.draft} editable={editable} onClosed={() => setFresh(null)} /> : null}
          {data.items.map((c) => (
            <SizeChartCard key={c.id} chart={c} editable={editable} />
          ))}
          {data.items.length === 0 && !fresh ? (
            <p className="border border-dashed border-border p-6 text-sm text-muted-foreground">
              No size charts yet. {editable ? "Start one from New chart: hats, boots and belts come with the usual measurements to check and edit." : ""}
            </p>
          ) : null}
        </div>
      )}
    </>
  );
}

function NewChartMenu({ onPick }: { onPick: (d: ChartDraft) => void }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button type="button" className="h-11 gap-2 sm:h-9" />}>
        <Plus aria-hidden strokeWidth={1.5} />
        New chart
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        {STARTS.map((s) => (
          <DropdownMenuItem key={s.label} className="min-h-11 px-2 md:min-h-9" onClick={() => onPick(s.draft)}>
            {s.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function SizeChartsSkeleton() {
  return (
    <div className="grid gap-4" aria-busy aria-label="Loading">
      {[0, 1, 2].map((i) => (
        <div key={i} className="grid gap-3 border border-border p-4 sm:p-5">
          <Skeleton className={cn("h-5", skeletonWidth(i))} />
          <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
          <Skeleton className="h-28 w-full" />
        </div>
      ))}
    </div>
  );
}
