"use client";

import { Plus, Ruler, Trash2, X } from "lucide-react";
import { memo, useId, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";
import { cn } from "@/lib/utils";

import { type SizeChart, useDeleteSizeChart, useSaveSizeChart, useSizeChartUsers } from "../api/size-charts";
import {
  addColumn,
  addRow,
  CHART_LIMITS,
  type ChartDraft,
  KIND_OPTIONS,
  removeColumn,
  removeRow,
  sameChart,
  setCell,
  setColumn,
} from "../lib/size-chart";

const LABEL = "text-[0.6875rem] tracking-[0.18em] text-muted-foreground uppercase";
const CELL = "h-11 min-w-20 text-base sm:h-9 sm:min-w-24 sm:text-sm";

const draftOf = (c: SizeChart): ChartDraft => ({ name: c.name, kind: c.kind, columns: c.columns, rows: c.rows, note: c.note });

type Props = {
  /** A saved chart; absent for a new one started from `start`. */
  chart?: SizeChart;
  start?: ChartDraft;
  editable: boolean;
  /** A new chart's card closes after it is added or discarded. */
  onClosed?: () => void;
  /** A new chart once saved, so a product can link it at once. */
  onSaved?: (chart: SizeChart) => void;
};

/** One size chart, edited in place: name, kind, the table and the note. Saving makes it live on every linked product. */
export const SizeChartCard = memo(function SizeChartCard({ chart, start, editable, onClosed, onSaved }: Props) {
  const id = useId();
  const save = useSaveSizeChart();
  const remove = useDeleteSizeChart();
  const saved = chart ? draftOf(chart) : null;
  const [base, setBase] = useState<ChartDraft | null>(saved);
  const [draft, setDraft] = useState<ChartDraft>(saved ?? start ?? { name: "", kind: "other", columns: [""], rows: [], note: "" });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [said, setSaid] = useState("");
  const [confirm, setConfirm] = useState(false);
  const dirty = !base || !sameChart(draft, base);
  // Saved elsewhere: take the new chart when nothing here is unsaved.
  if (saved && base && !sameChart(saved, base) && !dirty) {
    setBase(saved);
    setDraft(saved);
  }
  const off = !editable || save.isPending;
  const edit = (next: ChartDraft) => {
    setDraft(next);
    setSaid("");
  };

  const submit = () => {
    setErrors({});
    setSaid("");
    save.mutate(
      { ...draft, id: chart?.id, version: chart?.version ?? 0 },
      {
        onSuccess: (c) => {
          if (!chart) {
            onSaved?.(c);
            onClosed?.();
            return;
          }
          setBase(draftOf(c));
          setDraft(draftOf(c));
          setSaid(c.live_products > 0 ? `Saved. The store shows it on ${c.live_products} ${c.live_products === 1 ? "product" : "products"} within a minute.` : "Saved.");
        },
        onError: (e) => {
          if (e instanceof ApiError && e.fields) setErrors(e.fields);
          setSaid(e instanceof ApiError && e.status === 409 ? "Someone else saved this chart. Discard to see their version." : errorMessage(e));
        },
      },
    );
  };

  const title = chart ? chart.name : draft.name || "New size chart";
  return (
    <section aria-labelledby={`${id}-title`} className="grid gap-4 border border-border bg-background p-4 sm:p-5">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 id={`${id}-title`} className="flex items-center gap-2 font-display text-lg text-foreground">
            <Ruler aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground" />
            <span className="truncate">{title}</span>
          </h2>
          <p className="text-sm text-muted-foreground">{chart ? usedBy(chart) : "Not saved yet."}</p>
        </div>
        {chart && editable ? (
          <Button type="button" variant="ghost" className="h-11 gap-2 text-muted-foreground sm:h-9" disabled={save.isPending} onClick={() => setConfirm(true)}>
            <Trash2 aria-hidden strokeWidth={1.5} />
            Delete
          </Button>
        ) : null}
      </header>

      <fieldset disabled={off} className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_12rem]">
        <div className="grid gap-1">
          <label htmlFor={`${id}-name`} className={LABEL}>
            Name
          </label>
          <Input
            id={`${id}-name`}
            value={draft.name}
            maxLength={CHART_LIMITS.name}
            placeholder="Hats by head size"
            aria-invalid={!!errors.name}
            onChange={(e) => edit({ ...draft, name: e.target.value })}
            className="h-11 text-base sm:h-9 sm:text-sm"
          />
          {errors.name ? <p className="text-xs text-danger">{errors.name}</p> : null}
        </div>
        <div className="grid gap-1">
          <label htmlFor={`${id}-kind`} className={LABEL}>
            Kind
          </label>
          <PxSelect
            id={`${id}-kind`}
            value={draft.kind}
            items={KIND_OPTIONS}
            disabled={off}
            invalid={!!errors.kind}
            onChange={(v) => edit({ ...draft, kind: v as ChartDraft["kind"] })}
            className="h-11 w-full sm:h-9"
          />
          {errors.kind ? <p className="text-xs text-danger">{errors.kind}</p> : null}
        </div>
      </fieldset>

      <ChartTable draft={draft} errors={errors} disabled={off} onChange={edit} label={`${id}-table`} />

      <div className="grid gap-1">
        <label htmlFor={`${id}-note`} className={LABEL}>
          How to measure
        </label>
        <Textarea
          id={`${id}-note`}
          value={draft.note}
          rows={2}
          disabled={off}
          maxLength={CHART_LIMITS.note}
          aria-invalid={!!errors.note}
          placeholder="Measure around your head, just above the ears."
          onChange={(e) => edit({ ...draft, note: e.target.value })}
          className="min-h-16 text-base sm:text-sm"
        />
        {errors.note ? <p className="text-xs text-danger">{errors.note}</p> : null}
        {!chart && start && start.rows.length > 1 ? (
          <p className="text-xs text-muted-foreground">These are the usual measurements. Check them against your maker&apos;s chart before linking.</p>
        ) : null}
      </div>

      {editable ? (
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" className="h-11 sm:h-9" disabled={!dirty || save.isPending} onClick={submit}>
            {save.isPending ? "Saving" : chart ? "Save chart" : "Add chart"}
          </Button>
          {dirty ? (
            <Button
              type="button"
              variant="ghost"
              className="h-11 sm:h-9"
              disabled={save.isPending}
              onClick={() => {
                setErrors({});
                setSaid("");
                if (base) setDraft(base);
                else onClosed?.();
              }}
            >
              Discard
            </Button>
          ) : null}
          {chart && chart.live_products > 0 && dirty && !said ? (
            <p className="text-xs text-muted-foreground">{`Live on ${chart.live_products} ${chart.live_products === 1 ? "product" : "products"} once saved.`}</p>
          ) : null}
          {said ? (
            <p role="status" aria-live="polite" className={cn("text-sm", save.isError ? "text-danger" : "text-muted-foreground")}>
              {said}
            </p>
          ) : null}
        </div>
      ) : null}

      {chart ? <DeleteChart chart={chart} open={confirm} onOpenChange={setConfirm} remove={remove} /> : null}
    </section>
  );
});

function usedBy(c: SizeChart): string {
  const changed = c.updated_by_name ? ` Changed by ${c.updated_by_name} on ${formatDateIst(new Date(c.updated_at))}.` : "";
  if (c.products === 0) return `Not linked to a product yet.${changed}`;
  const n = `${c.products} ${c.products === 1 ? "product" : "products"}`;
  return `Linked to ${n}, ${c.live_products} on the store.${changed}`;
}

type TableProps = { draft: ChartDraft; errors: Record<string, string>; disabled: boolean; onChange: (d: ChartDraft) => void; label: string };

/** The chart as a grid of boxes: the first row names the columns. Scrolls sideways on a phone. */
function ChartTable({ draft, errors, disabled, onChange, label }: TableProps) {
  // The table's first problem, in one line under it (each box with a problem is also marked).
  const problem = Object.entries(errors).find(([k]) => /^(columns|rows)/.test(k))?.[1];
  return (
    <div className="grid gap-2">
      <p id={label} className={LABEL}>
        Table
      </p>
      {/* relative: the hidden column label is placed inside this box, so it never widens the page. */}
      <div className="relative overflow-x-auto border border-border">
        <table aria-labelledby={label} className="w-full border-collapse text-sm">
          <thead>
            <tr>
              {draft.columns.map((c, i) => (
                <th key={i} scope="col" className="border-b border-border bg-muted/40 p-1 text-left font-normal sm:p-1.5">
                  {/* On phones the remove button sits under the name, so three measurements fit without sliding. */}
                  <div className="flex flex-col items-end gap-1 sm:flex-row sm:items-center">
                    <Input
                      value={c}
                      disabled={disabled}
                      maxLength={CHART_LIMITS.cell}
                      placeholder={i === 0 ? "Size" : "Measure"}
                      aria-label={`Column ${i + 1} name`}
                      aria-invalid={!!errors[`columns.${i}`]}
                      onChange={(e) => onChange(setColumn(draft, i, e.target.value))}
                      className={cn(CELL, "font-medium")}
                    />
                    {draft.columns.length > 1 ? (
                      <IconButton label={`Remove column ${c || i + 1}`} disabled={disabled} onClick={() => onChange(removeColumn(draft, i))} />
                    ) : null}
                  </div>
                </th>
              ))}
              <th scope="col" className="w-12 border-b border-border bg-muted/40 p-1.5">
                <span className="sr-only">Remove a row</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {draft.rows.map((r, ri) => (
              <tr key={ri} className="border-b border-border last:border-b-0">
                {r.map((cell, ci) => (
                  <td key={ci} className="p-1 sm:p-1.5">
                    <Input
                      value={cell}
                      disabled={disabled}
                      maxLength={CHART_LIMITS.cell}
                      aria-label={`Row ${ri + 1}, ${draft.columns[ci] || `column ${ci + 1}`}`}
                      aria-invalid={!!errors[`rows.${ri}.${ci}`]}
                      onChange={(e) => onChange(setCell(draft, ri, ci, e.target.value))}
                      className={cn(CELL, "tabular-nums")}
                    />
                  </td>
                ))}
                <td className="p-1 sm:p-1.5">
                  <IconButton label={`Remove row ${ri + 1}`} disabled={disabled} onClick={() => onChange(removeRow(draft, ri))} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {problem ? <p className="text-xs text-danger">{problem}</p> : null}
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          className="h-11 gap-2 sm:h-9"
          disabled={disabled || draft.rows.length >= CHART_LIMITS.rows}
          onClick={() => onChange(addRow(draft))}
        >
          <Plus aria-hidden strokeWidth={1.5} />
          Add a row
        </Button>
        <Button
          type="button"
          variant="outline"
          className="h-11 gap-2 sm:h-9"
          disabled={disabled || draft.columns.length >= CHART_LIMITS.columns}
          onClick={() => onChange(addColumn(draft))}
        >
          <Plus aria-hidden strokeWidth={1.5} />
          Add a column
        </Button>
      </div>
    </div>
  );
}

function IconButton({ label, disabled, onClick }: { label: string; disabled: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-label={label}
      disabled={disabled}
      onClick={onClick}
      className="inline-flex size-11 shrink-0 items-center justify-center text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40 sm:size-9"
    >
      <X aria-hidden className="size-4" strokeWidth={1.5} />
    </button>
  );
}

type DeleteProps = { chart: SizeChart; open: boolean; onOpenChange: (o: boolean) => void; remove: ReturnType<typeof useDeleteSizeChart> };

/** Deleting asks first, and names the products that still use the chart (they must choose another one first). */
function DeleteChart({ chart, open, onOpenChange, remove }: DeleteProps) {
  const users = useSizeChartUsers(chart.id, open);
  const list = users.data?.items ?? [];
  const blocked = list.length > 0;
  // Never "No product uses it" when that could not be read, or while an earlier answer is being read again.
  const unknown = users.isError || users.isFetching;
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(o) => {
        if (!o) remove.reset();
        onOpenChange(o);
      }}
      title={`Delete ${chart.name}?`}
      description={
        users.isError
          ? "Which products use this chart could not be read just now, so it cannot be deleted yet. Please try again in a moment."
          : blocked
            ? "These products still use this chart. Choose another chart on them first."
            : unknown
              ? "Checking which products use this chart."
              : "No product uses it. It cannot be brought back."
      }
      confirmLabel="Delete chart"
      pendingLabel="Deleting"
      destructive
      pending={remove.isPending}
      submitDisabled={users.isPending || unknown || blocked}
      error={remove.isError ? errorMessage(remove.error) : null}
      onConfirm={() => remove.mutate(chart.id, { onSuccess: () => onOpenChange(false) })}
    >
      {blocked ? (
        <ul className="grid gap-1 text-sm text-foreground">
          {list.map((u) => (
            <li key={u.id}>{u.name}</li>
          ))}
        </ul>
      ) : null}
    </ConfirmDialog>
  );
}
