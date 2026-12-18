"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { StoreLinkField } from "@/components/shared/store-link-field";

type Props = { value: string; error?: string; disabled: boolean; onChange: (slug: string) => void };

const PREFIX = "/products/";

/** Picks the product a featured section shows, by photo and name, from the products on the store. */
export function ProductPicker({ value, error, disabled, onChange }: Props) {
  const id = useId();
  return (
    <FormField id={id} label="Product" error={error} hint="Only products on the store are listed.">
      <StoreLinkField field={fieldProps(id, error, true)} value={value ? PREFIX + value : ""} disabled={disabled} products onChange={(href) => onChange(href.startsWith(PREFIX) ? href.slice(PREFIX.length) : "")} />
    </FormField>
  );
}
