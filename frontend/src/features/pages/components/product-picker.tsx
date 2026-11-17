"use client";

import { useId, useMemo } from "react";

import { FormField } from "@/components/shared/form-field";
import { PxSelect } from "@/components/shared/px-select";
import { useProducts } from "@/features/catalog/api/hooks";
import { DEFAULT_FILTERS } from "@/features/catalog/lib/product-filters";

type Props = { value: string; error?: string; disabled: boolean; onChange: (slug: string) => void };

/** Picks the product a featured section shows, from the products on the store. */
export function ProductPicker({ value, error, disabled, onChange }: Props) {
  const id = useId();
  const list = useProducts({ ...DEFAULT_FILTERS, size: 100, status: "active", sort: "name" }, true);
  const items = useMemo(() => {
    const rows = (list.data?.items ?? []).map((p) => ({ value: p.slug, label: p.name }));
    // A product chosen earlier that is not on the store now still shows, so nothing is silently swapped.
    if (value && !rows.some((r) => r.value === value)) rows.unshift({ value, label: `Not in the list: ${value}` });
    return [{ value: "", label: list.isPending ? "Loading products" : "Choose a product" }, ...rows];
  }, [list.data, list.isPending, value]);
  return (
    <FormField id={id} label="Product" error={error} hint={list.isError ? "The products did not load. Try again in a moment." : "Only products on the store are listed."}>
      <PxSelect id={id} value={value} items={items} disabled={disabled || list.isPending} invalid={Boolean(error)} describedBy={error ? `${id}-error` : `${id}-hint`} placeholder={list.isPending ? "Loading products" : "Choose a product"} onChange={onChange} />
    </FormField>
  );
}
