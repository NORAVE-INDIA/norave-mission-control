"use client";

import { Ruler } from "lucide-react";
import { useState } from "react";

import { QuickEdit } from "@/components/shared/quick-edit";
import { Reveal } from "@/components/shared/reveal";
import type { Side } from "@/components/shared/side-tabs";
import { Button } from "@/components/ui/button";
import type { TagRules } from "@/lib/tags";

import { useSizeCharts } from "../api/size-charts";
import { fitsSide } from "../lib/made-for";
import { CHART_STARTS, type ChartDraft, withChartSizes } from "../lib/size-chart";

type Row = { key: string; name: string; chart: ChartDraft };

type Props = { madeFor: string; sizes: string[]; rules: TagRules; disabled: boolean; onSizes: (sizes: string[]) => void };

/**
 * Fills the sizes from a size chart instead of typing them: the saved charts first, then the usual ones for whoever the
 * piece is for. It adds to what is there, so a piece for everyone can take the men's and then the women's.
 */
export function SizesFromChart({ madeFor, sizes, rules, disabled, onSizes }: Props) {
  const [open, setOpen] = useState(false);
  const [cut, setCut] = useState(false);
  const saved = useSizeCharts().data?.items ?? [];
  const names = new Set(saved.map((c) => c.name));
  const fits = (side?: Side) => !side || fitsSide(madeFor, side);
  const rows: Row[] = [
    ...saved.map((c) => ({ key: c.id, name: c.name, chart: c })),
    ...CHART_STARTS.filter((s) => s.draft.name && fits(s.side) && !names.has(s.draft.name)).map((s) => ({ key: s.label, name: s.label, chart: s.draft })),
  ];
  const pick = (chart: ChartDraft) => {
    const added = withChartSizes(sizes, chart, rules);
    setCut(added.overLimit.length > 0);
    onSizes(added.values);
    setOpen(false);
  };
  return (
    <div className="grid justify-items-start gap-1">
      <QuickEdit
        open={open}
        onOpenChange={setOpen}
        title="Sizes from a chart"
        description="They join the sizes above. Take off any you do not make."
        trigger={
          <Button type="button" variant="outline" disabled={disabled} className="h-11 gap-2 px-3 sm:h-9">
            <Ruler aria-hidden strokeWidth={1.5} />
            Fill from a size chart
          </Button>
        }
      >
        <ul className="-mx-4 -my-4 divide-y divide-border">
          {rows.map((r) => (
            <li key={r.key}>
              <button type="button" onClick={() => pick(r.chart)} className="grid min-h-11 w-full gap-0.5 px-4 py-2 text-left text-sm outline-none transition-colors duration-150 hover:bg-surface focus-visible:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset">
                <span className="truncate text-foreground">{r.name}</span>
                <span className="truncate text-xs text-muted-foreground tabular-nums">{r.chart.rows.map((x) => x[0]).join(", ")}</span>
              </button>
            </li>
          ))}
        </ul>
      </QuickEdit>
      <Reveal show={cut}>
        <p role="status" className="text-xs text-foreground">
          A product holds {rules.max} sizes, so the last ones were left out.
        </p>
      </Reveal>
    </div>
  );
}
