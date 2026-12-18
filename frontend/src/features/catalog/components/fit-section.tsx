"use client";

import { memo } from "react";
import { Controller, useFormContext } from "react-hook-form";

import type { ProductFormValues } from "../lib/product-form";
import { EditorSection } from "./editor-section";
import { FieldGroup } from "./field-group";
import { TextField } from "./form-fields";
import { SizeChartField } from "./size-chart-field";

/** Most letters a fit note takes, the same as the server. */
export const FIT_NOTE_MAX = 200;

/**
 * Size and fit (Phase 4, step 4a; in place since E2d): the size chart shoppers open from the size picker, picked from a
 * preview or made right here, and one line on how it fits. Saved with the product and live once published.
 */
export const FitSection = memo(function FitSection({ disabled }: { disabled: boolean }) {
  const { control } = useFormContext<ProductFormValues>();
  return (
    <EditorSection id="fit" title="Size and fit" description="The chart shoppers open from the size picker, and a line on how it fits.">
      <FieldGroup disabled={disabled}>
        <Controller control={control} name="size_chart_id" render={({ field }) => <SizeChartField value={field.value ?? ""} onChange={(id) => field.onChange(id)} disabled={disabled} />} />
        <TextField name="fit_note" label="Fit note" counter={FIT_NOTE_MAX} placeholder="Runs half a size small, so order a size up." />
      </FieldGroup>
    </EditorSection>
  );
});
