"use client";

import { Check, Plus, Ruler, X } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import Link from "next/link";
import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { QuickEdit } from "@/components/shared/quick-edit";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { duration, ease, easeInOut } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { type SizeChart, useSizeCharts } from "../api/size-charts";
import { CHART_STARTS, type ChartDraft, KIND_OPTIONS } from "../lib/size-chart";
import { SizeChartCard } from "./size-chart-card";

const LABEL = "tracking-label text-[0.65rem] uppercase text-muted-foreground";
/** The preview shows this much of a chart, so it never needs to slide sideways on a phone. */
const SHOW = { columns: 3, rows: 4 } as const;
const ROW = "flex min-h-11 w-full items-center gap-3 px-4 py-2 text-left text-sm outline-none transition-colors duration-150 hover:bg-surface focus-visible:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset";

const kindLabel = (k: SizeChart["kind"]) => KIND_OPTIONS.find((o) => o.value === k)?.label ?? "Other";
const sizes = (n: number) => `${n} ${n === 1 ? "size" : "sizes"}`;

/** The top of the chart as shoppers will see it: its first sizes and measurements. */
function ChartPreview({ chart }: { chart: SizeChart }) {
  const cols = chart.columns.slice(0, SHOW.columns);
  const more = [chart.rows.length > SHOW.rows ? `${sizes(chart.rows.length - SHOW.rows)} more` : "", chart.columns.length > SHOW.columns ? `${chart.columns.length - SHOW.columns} more ${chart.columns.length - SHOW.columns === 1 ? "measurement" : "measurements"}` : ""].filter(Boolean);
  return (
    <div className="grid gap-2 border border-border p-3 sm:p-4">
      <p className="flex flex-wrap items-baseline gap-x-2 text-sm">
        <span className="font-medium text-foreground">{chart.name}</span>
        <span className="text-xs text-muted-foreground">{kindLabel(chart.kind)}</span>
      </p>
      <table className="w-full table-fixed text-sm">
        <thead>
          <tr>
            {cols.map((c, i) => (
              <th key={i} scope="col" className="truncate border-b border-border pb-1 text-left text-xs font-normal text-muted-foreground">
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="tabular-nums">
          {chart.rows.slice(0, SHOW.rows).map((r, i) => (
            <tr key={i}>
              {cols.map((_, j) => (
                <td key={j} className="truncate py-1 pr-2 text-foreground">
                  {r[j]}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      {more.length ? <p className="text-xs text-muted-foreground">And {more.join(", ")}.</p> : null}
    </div>
  );
}

type Props = { value: string; onChange: (id: string) => void; disabled: boolean };

/**
 * The product's size chart, in place (E2d): a preview of the linked chart, a list to change it, and a new chart made
 * right here from the usual measurements, linked the moment it is saved. Linking is saved with the product.
 */
export function SizeChartField({ value, onChange, disabled }: Props) {
  const charts = useSizeCharts();
  const reduce = useReducedMotion();
  const [picking, setPicking] = useState(false);
  const [making, setMaking] = useState(false);
  const [start, setStart] = useState<{ key: number; draft: ChartDraft } | null>(null);
  // A new chart is not added until saved, so closing the sheet any other way asks first.
  const [leaving, setLeaving] = useState(false);
  const items = charts.data?.items ?? [];
  const chart = items.find((c) => c.id === value);
  const pick = (id: string) => {
    setPicking(false);
    if (id !== value) onChange(id);
  };

  return (
    <div className="grid gap-2">
      <span className={LABEL}>Size chart</span>
      {/* Loading, a problem, the preview and the empty note cross fade: in with ease out, out with ease in and out. */}
      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={charts.isPending ? "loading" : charts.isError ? "error" : (chart?.id ?? (value ? "gone" : "none"))}
          initial={reduce ? { opacity: 0 } : { opacity: 0, y: 4 }}
          animate={{ opacity: 1, y: 0, transition: { duration: duration.fast, ease } }}
          exit={{ opacity: 0, transition: { duration: duration.fast * 0.6, ease: easeInOut } }}
        >
          {charts.isPending ? (
            <div aria-busy aria-label="Loading the size chart" className="grid gap-2 border border-border p-3 sm:p-4">
              <Skeleton className="h-4 w-[55%]" />
              <Skeleton className="h-16 w-full" />
            </div>
          ) : charts.isError ? (
            <p role="alert" className="text-sm text-danger">
              The size charts could not load. Please try again.
            </p>
          ) : chart ? (
            <ChartPreview chart={chart} />
          ) : (
            <p className="border border-dashed border-border p-3 text-sm text-muted-foreground sm:p-4">{value ? "The linked chart was deleted, so choose another." : "No size chart yet. Without one the store links to the Size guide page, when there is one."}</p>
          )}
        </motion.div>
      </AnimatePresence>
      <div className="flex flex-wrap items-center gap-2">
        {items.length > 0 ? (
          <QuickEdit
            open={picking}
            onOpenChange={setPicking}
            title="Choose a size chart"
            description="Shoppers open it from the size picker once the product is saved and published."
            trigger={
              <Button type="button" variant="outline" disabled={disabled} className="h-11 gap-2 px-4 sm:h-9">
                <Ruler aria-hidden strokeWidth={1.5} />
                {chart ? "Change chart" : "Choose a chart"}
              </Button>
            }
          >
            <ul className="-mx-4 -my-4 divide-y divide-border">
              {items.map((c) => (
                <li key={c.id}>
                  <button type="button" aria-current={c.id === value || undefined} onClick={() => pick(c.id)} className={ROW}>
                    <span className="grid min-w-0 flex-1">
                      <span className="truncate text-foreground">{c.name}</span>
                      <span className="truncate text-xs text-muted-foreground">
                        {kindLabel(c.kind)}, {sizes(c.rows.length)}, {c.columns.join(", ")}
                      </span>
                    </span>
                    <Check aria-hidden strokeWidth={1.5} className={cn("size-4 shrink-0 transition-[opacity,transform] duration-150", c.id === value ? "scale-100 opacity-100" : "scale-75 opacity-0")} />
                  </button>
                </li>
              ))}
              {value ? (
                <li>
                  <button type="button" onClick={() => pick("")} className={cn(ROW, "text-muted-foreground")}>
                    <X aria-hidden strokeWidth={1.5} className="size-4 shrink-0" />
                    No size chart
                  </button>
                </li>
              ) : null}
            </ul>
          </QuickEdit>
        ) : null}
        <QuickEdit
          open={making}
          onOpenChange={setMaking}
          title="Make a new chart"
          description="Start from the usual measurements, then check them against your maker's chart."
          trigger={
            <Button type="button" variant="ghost" disabled={disabled} className="h-11 gap-2 px-4 sm:h-9">
              <Plus aria-hidden strokeWidth={1.5} />
              Make a new chart
            </Button>
          }
        >
          <ul className="-mx-4 -my-4 divide-y divide-border">
            {CHART_STARTS.map((s) => (
              <li key={s.label}>
                <button
                  type="button"
                  onClick={() => {
                    setMaking(false);
                    setStart({ key: Date.now(), draft: s.draft });
                  }}
                  className={ROW}
                >
                  <span className="grid min-w-0 flex-1">
                    <span className="truncate text-foreground">{s.label}</span>
                    {s.draft.rows.length > 1 ? <span className="truncate text-xs text-muted-foreground">{sizes(s.draft.rows.length)}, {s.draft.columns.join(", ")}</span> : null}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </QuickEdit>
        <Link href="/size-charts" className="inline-flex min-h-11 items-center px-1 text-sm text-muted-foreground underline underline-offset-4 hover:text-foreground sm:min-h-9">
          All size charts
        </Link>
      </div>
      <DetailSheet open={start !== null} onOpenChange={(o) => !o && setLeaving(true)} title="New size chart" description="Linked to this product once added.">
        {start ? <SizeChartCard key={start.key} start={start.draft} editable onSaved={(c) => onChange(c.id)} onClosed={() => setStart(null)} /> : null}
      </DetailSheet>
      <ConfirmDialog
        open={leaving}
        onOpenChange={setLeaving}
        title="Leave this chart?"
        description="It is not added yet, so the table set up here is let go."
        confirmLabel="Leave it"
        onConfirm={() => {
          setLeaving(false);
          setStart(null);
        }}
      />
    </div>
  );
}
