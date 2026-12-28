"use client";

import { memo, useId, useState } from "react";
import { Controller, useFormContext, useWatch } from "react-hook-form";

import { FormField } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { publicUrl, storeBase } from "@/lib/seo";

import type { Product } from "../api/schemas";
import { DESCRIPTION_MAX } from "../lib/product-form-schema";
import type { ProductFormValues } from "../lib/product-form";
import { slugify } from "../lib/slug";
import { AddSubBrandDialog } from "./add-sub-brand-dialog";
import { EditorSection } from "./editor-section";
import { FieldGroup } from "./field-group";
import { TextAreaField, TextField } from "./form-fields";
import { MadeForChoice } from "./made-for-choice";
import { SellStateChoice } from "./sell-state-choice";
import { SubBrandField } from "./sub-brand-field";

type Props = { product: Product; disabled: boolean };

/** Name, web address with a live preview, description, sub brand and the SKU prefix. */
export const BasicsSection = memo(function BasicsSection({ product, disabled }: Props) {
  const { control, setValue, getValues } = useFormContext<ProductFormValues>();
  const slug = useWatch({ control, name: "slug" });
  const [addingBrand, setAddingBrand] = useState(false);
  const base = storeBase();
  const hasVariants = product.variants.length > 0;
  const slugChanged = slug !== product.slug;
  const sellId = useId();
  const madeForId = useId();

  return (
    <EditorSection id="basics" title="Basics" description="What the product is called and where it lives on the store.">
      <FieldGroup disabled={disabled}>
        <TextField name="name" label="Name" />
        <div className="grid gap-2">
          <div className="flex items-end gap-2">
            <TextField name="slug" label="Web address" className="min-w-0 flex-1" />
            <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" onClick={() => setValue("slug", slugify(getValues("name")), { shouldDirty: true, shouldValidate: true })}>
              Make from name
            </Button>
          </div>
          <p className="text-xs break-all text-muted-foreground">{publicUrl(base, "products", slug || "web-address")}</p>
          {product.first_published_at && slugChanged ? <p className="text-xs text-foreground">Changing this keeps the old link working by redirecting it.</p> : null}
        </div>
        <Controller
          control={control}
          name="sell_state"
          render={({ field, fieldState }) => (
            <FormField id={sellId} label="How it is sold" error={fieldState.error?.message}>
              <SellStateChoice value={field.value} onChange={field.onChange} disabled={disabled} />
            </FormField>
          )}
        />
        <Controller
          control={control}
          name="made_for"
          render={({ field, fieldState }) => (
            <FormField id={madeForId} label="Made for" error={fieldState.error?.message} hint="The side of the store it shows on, and the shoppers Google shows it to.">
              <MadeForChoice value={field.value} onChange={field.onChange} disabled={disabled} describedBy={`${madeForId}-hint`} />
            </FormField>
          )}
        />
        <TextAreaField name="description" label="Description" counter={DESCRIPTION_MAX} rows={6} hint="Leave an empty line for a new paragraph. **Two stars** around words make them bold, and a line that starts with - makes a list." aiField="catalog.description" />
        <Controller control={control} name="sub_brand_id" render={({ field }) => <SubBrandField value={field.value} onChange={field.onChange} onAdd={() => setAddingBrand(true)} disabled={disabled} />} />
        <TextField name="sku_prefix" label="SKU prefix" upper disabled={hasVariants} hint={hasVariants ? "Locked because this product already has variants, so SKUs stay in step." : "For example NRV-HAT, used to make SKUs."} />
      </FieldGroup>
      <AddSubBrandDialog open={addingBrand} onOpenChange={setAddingBrand} onAdded={(id) => setValue("sub_brand_id", id, { shouldDirty: true })} />
    </EditorSection>
  );
});
