"use client";

import Link from "next/link";
import { memo } from "react";
import { useFormContext, useWatch } from "react-hook-form";

import { useSizeCharts } from "../api/size-charts";
import type { ProductFormValues } from "../lib/product-form";
import { EditorSection } from "./editor-section";
import { FieldGroup } from "./field-group";
import { SelectField, TextField } from "./form-fields";

/** Most letters a fit note takes, the same as the server. */
export const FIT_NOTE_MAX = 200;

/**
 * Size and fit (Phase 4, step 4a): the size chart shoppers open from the size picker, and one line on how it fits.
 * Saved with the product and live once published. Charts themselves are built on the Size charts screen.
 */
export const FitSection = memo(function FitSection({ disabled }: { disabled: boolean }) {
  const { control } = useFormContext<ProductFormValues>();
  const charts = useSizeCharts();
  const chosen = useWatch({ control, name: "size_chart_id" });
  const items = [{ value: "", label: "No size chart" }, ...(charts.data?.items ?? []).map((c) => ({ value: c.id, label: c.name }))];
  const chart = charts.data?.items.find((c) => c.id === chosen);
  return (
    <EditorSection id="fit" title="Size and fit" description="The chart shoppers open from the size picker, and a line on how it fits.">
      <FieldGroup disabled={disabled}>
        <SelectField
          name="size_chart_id"
          label="Size chart"
          items={items}
          hint={chart ? `${chart.columns.join(", ")}. ${chart.rows.length} ${chart.rows.length === 1 ? "row" : "rows"}.` : "Without a chart the store links to the Size guide page, when there is one."}
        />
        <TextField name="fit_note" label="Fit note" counter={FIT_NOTE_MAX} placeholder="Runs half a size small, so order a size up." />
        <p className="text-sm">
          <Link href="/size-charts" className="inline-flex min-h-11 items-center text-foreground underline underline-offset-4 sm:min-h-8">
            Build or change size charts
          </Link>
        </p>
      </FieldGroup>
    </EditorSection>
  );
});
