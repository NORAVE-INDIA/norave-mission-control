"use client";

import { Check, X } from "lucide-react";
import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/lib/api/client";
import { groupedBarcode } from "@/lib/barcode";
import { cn } from "@/lib/utils";

import { useImportBarcodes } from "../api/hooks";
import type { ImportResult } from "../api/schemas";
import { readSheet } from "../lib/sheet";

type Props = { open: boolean; onClose: () => void; onDone: (said: string) => void };

/**
 * Import GS1 codes from a sheet: choose a CSV file or paste rows from a spreadsheet (SKU and barcode). Check shows every
 * line with what it will do or why it cannot; Save is offered only when every line is good, and saves them all at once.
 */
export function ImportSheetDialog({ open, onClose, onDone }: Props) {
  const id = useId();
  const run = useImportBarcodes();
  const [text, setText] = useState("");
  const [problem, setProblem] = useState("");
  const [checked, setChecked] = useState<ImportResult | null>(null);
  const good = !!checked && checked.lines.every((l) => !l.problem);
  const bad = checked?.lines.filter((l) => l.problem).length ?? 0;

  const reset = () => {
    setText("");
    setProblem("");
    setChecked(null);
    run.reset();
  };
  const send = (save: boolean) => {
    const sheet = readSheet(text);
    setProblem(sheet.problem);
    if (sheet.problem) return;
    run.mutate(
      { lines: sheet.lines, save },
      {
        onSuccess: (r) => {
          if (save && r.saved > 0) {
            reset();
            onDone(`${r.saved} GS1 ${r.saved === 1 ? "barcode was" : "barcodes were"} given.`);
            onClose();
          } else setChecked(r);
        },
      },
    );
  };

  return (
    <FormModal
      open={open}
      onOpenChange={(o) => {
        if (!o && !run.isPending) {
          reset();
          onClose();
        }
      }}
      title="Import GS1 barcodes"
      description="Two columns: the size's SKU and its GS1 barcode. Nothing saves until every line is good."
      submitLabel={good ? `Give ${checked.lines.length} ${checked.lines.length === 1 ? "barcode" : "barcodes"}` : "Check the sheet"}
      savingLabel={good ? "Saving" : "Checking"}
      pending={run.isPending}
      submitDisabled={!text.trim()}
      error={run.error ? errorMessage(run.error) : problem || null}
      onSubmit={() => send(good)}
    >
      <FormField id={`${id}-file`} label="A CSV file" hint="Saved from a spreadsheet as CSV.">
        <input
          {...fieldProps(`${id}-file`, undefined, true)}
          type="file"
          accept=".csv,text/csv,text/plain"
          disabled={run.isPending}
          className="text-sm text-foreground file:mr-3 file:min-h-11 file:border file:border-border file:bg-surface file:px-3 file:text-sm file:text-foreground sm:file:min-h-9"
          onChange={async (e) => {
            const f = e.target.files?.[0];
            if (!f) return;
            setText(await f.text());
            setChecked(null);
            run.reset();
          }}
        />
      </FormField>
      <FormField id={`${id}-paste`} label="Or paste the rows">
        <Textarea
          {...fieldProps(`${id}-paste`)}
          value={text}
          rows={5}
          disabled={run.isPending}
          placeholder={"SKU\tBarcode\nNRV-HAT-M\t8901234567890"}
          className="font-mono text-xs"
          onChange={(e) => {
            setText(e.target.value);
            setChecked(null);
            run.reset();
          }}
        />
      </FormField>
      {checked ? (
        <div className="grid gap-2">
          <p role="status" className={cn("text-sm", bad ? "text-danger" : "text-foreground")}>
            {bad ? `${bad} of ${checked.lines.length} ${checked.lines.length === 1 ? "line needs" : "lines need"} a fix. Fix the sheet, then check it again.` : `All ${checked.lines.length} lines are good.`}
          </p>
          <ul className="grid max-h-60 divide-y divide-border overflow-y-auto border border-border">
            {checked.lines.map((l) => (
              <li key={l.line} className="flex items-start gap-3 px-3 py-2 text-sm">
                {l.problem ? <X aria-label="Needs a fix" className="mt-0.5 size-4 shrink-0 text-danger" /> : <Check aria-label="Good" className="mt-0.5 size-4 shrink-0 text-foreground" />}
                <span className="grid min-w-0">
                  <span className="truncate text-foreground">{`Line ${l.line} · ${l.product_name ? `${l.product_name}, ${l.size}` : l.sku || "No SKU"}`}</span>
                  <span className={cn("text-xs", l.problem ? "text-danger" : "text-muted-foreground")}>{l.problem || groupedBarcode(l.code)}</span>
                </span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </FormModal>
  );
}
