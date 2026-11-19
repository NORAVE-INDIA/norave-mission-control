"use client";

import { memo, useId, useState } from "react";
import { Controller, useFormContext, useWatch } from "react-hook-form";
import { Scale } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { FormField } from "@/components/shared/form-field";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { formatPaise } from "@/lib/money";

import type { Product } from "../api/schemas";
import type { ProductFormValues } from "../lib/product-form";
import { GST_RATES } from "../lib/product-form-schema";
import { EditorSection } from "./editor-section";
import { FieldGroup } from "./field-group";
import { SelectField, TextAreaField, TextField, PriceField } from "./form-fields";
import { MonthYearField } from "./month-year-field";
import { variantName } from "./variant-row";

const RATE_ITEMS = [{ value: "", label: "Not set" }, ...GST_RATES.map((r) => ({ value: String(r), label: `${r} percent` }))];
const MAKER_ITEMS = [
  { value: "", label: "Not set" },
  { value: "manufacturer", label: "Manufacturer" },
  { value: "packer", label: "Packer" },
  { value: "importer", label: "Importer" },
];
const UNIT_ITEMS = [
  { value: "", label: "Not set" },
  { value: "unit", label: "Unit" },
  { value: "pair", label: "Pair" },
  { value: "set", label: "Set" },
];
const MADE_ITEMS = [
  { value: "", label: "Not set" },
  { value: "manufacture", label: "Made" },
  { value: "import", label: "Imported" },
];

function MadeMonth({ disabled }: { disabled: boolean }) {
  const id = useId();
  const { control } = useFormContext<ProductFormValues>();
  return (
    <Controller
      control={control}
      name="made_month"
      render={({ field, fieldState }) => (
        <FormField id={id} label="Month and year" error={fieldState.error?.message}>
          <MonthYearField id={id} label="Month and year" value={field.value} onChange={field.onChange} disabled={disabled} invalid={!!fieldState.error} describedBy={fieldState.error ? `${id}-error` : undefined} />
        </FormField>
      )}
    />
  );
}

/** HSN and GST, then the Legal Metrology details that must be printed on the pack and shown on the listing. */
export const LegalSection = memo(function LegalSection({ product, disabled }: { product: Product; disabled: boolean }) {
  const { control, setValue } = useFormContext<ProductFormValues>();
  const over = useWatch({ control, name: "gst_over_rate_percent" });
  const limit = useWatch({ control, name: "gst_band_limit" });
  const [opened, setBand] = useState(false);
  // Also shown whenever the form holds a value for it, for example after Discard puts the saved ones back.
  const band = opened || over !== "" || limit !== "";
  const bandId = useId();
  const variants = product.variants.filter((v) => v.status === "active");

  const toggleBand = (on: boolean) => {
    setBand(on);
    if (!on) {
      setValue("gst_over_rate_percent", "", { shouldDirty: true, shouldValidate: true });
      setValue("gst_band_limit", "", { shouldDirty: true, shouldValidate: true });
    }
  };

  return (
    <EditorSection id="legal" title="Tax and legal" description="The tax details for invoices and the facts the law asks to be shown with a product.">
      <FieldGroup disabled={disabled}>
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField name="hsn_code" label="HSN code" inputMode="numeric" hint="4, 6 or 8 digits, like 6506." />
          <SelectField name="gst_rate_percent" label="GST rate" items={RATE_ITEMS} />
        </div>
        <div className="grid gap-3">
          <div className="flex min-h-11 items-center gap-2 sm:min-h-9">
            <Checkbox id={bandId} checked={band} onCheckedChange={(c) => toggleBand(c === true)} />
            <Label htmlFor={bandId}>Different rate above a price per piece</Label>
          </div>
          {band ? (
            <div className="grid gap-4 sm:grid-cols-2">
              <PriceField name="gst_band_limit" label="Price limit per piece" hint="The rate above applies to pieces priced over this." />
              <SelectField name="gst_over_rate_percent" label="Rate above the limit" items={RATE_ITEMS} />
            </div>
          ) : null}
        </div>
        <p className="text-xs text-muted-foreground">Prices include GST. Your CA confirms these rates.</p>

        <div className="grid gap-4 border-t border-border pt-4">
          <h3 className="flex items-center gap-2 text-sm font-medium text-foreground"><TitleIcon icon={Scale} />Legal Metrology</h3>
          <TextField name="country_of_origin" label="Country of origin" />
          <div className="grid gap-4 sm:grid-cols-2">
            <SelectField name="maker_kind" label="Who makes it" items={MAKER_ITEMS} />
            <TextField name="maker_name" label="Name of the manufacturer, packer or importer" />
          </div>
          <TextAreaField name="maker_address" label="Full address" rows={3} counter={400} />
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField name="net_quantity_count" label="Net quantity" inputMode="numeric" hint="How many are in the pack." />
            <SelectField name="net_quantity_unit" label="Unit" items={UNIT_ITEMS} />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <MadeMonth disabled={disabled} />
            <SelectField name="made_kind" label="Month and year are for" items={MADE_ITEMS} />
          </div>
          <div className="grid gap-4 sm:grid-cols-3">
            <TextField name="care_name" label="Consumer care name" />
            <TextField name="care_phone" label="Consumer care phone" type="tel" inputMode="tel" />
            <TextField name="care_email" label="Consumer care email" type="email" inputMode="email" />
          </div>
          <div className="grid gap-1">
            <h4 className="text-sm font-medium text-foreground">MRP per variant</h4>
            <p className="text-xs text-muted-foreground">Inclusive of all taxes. It comes from Prices.</p>
            {variants.length === 0 ? (
              <p className="text-sm text-muted-foreground">No variants yet.</p>
            ) : (
              <ul className="divide-y divide-border border border-border">
                {variants.map((v) => (
                  <li key={v.id} className="flex items-center justify-between gap-3 px-3 py-2 text-sm">
                    <span className="min-w-0 truncate text-foreground">{variantName(v)}</span>
                    <span className="shrink-0 text-muted-foreground tabular-nums">{v.price ? formatPaise(v.price.mrp_paise) : "No price yet"}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      </FieldGroup>
    </EditorSection>
  );
});
