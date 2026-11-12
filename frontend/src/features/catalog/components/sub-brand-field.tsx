"use client";

import { Plus } from "lucide-react";
import { useId } from "react";

import { FormField } from "@/components/shared/form-field";
import { OptionSelect } from "@/components/shared/option-select";
import { Button } from "@/components/ui/button";

import { useSubBrands } from "../api/hooks";

type Props = {
  value: string;
  onChange: (id: string) => void;
  /** Opens the add dialog. The caller renders AddSubBrandDialog outside any form. */
  onAdd: () => void;
  disabled?: boolean;
  error?: string;
};

/** Pick a sub brand, or add one without leaving the page. */
export function SubBrandField({ value, onChange, onAdd, disabled, error }: Props) {
  const id = useId();
  const subBrands = useSubBrands();
  const items = [{ value: "", label: "No sub brand" }, ...(subBrands.data?.items ?? []).map((s) => ({ value: s.id, label: s.name }))];
  return (
    <FormField id={id} label="Sub brand" error={error}>
      <div className="flex gap-2">
        <OptionSelect id={id} value={value} items={items} disabled={disabled} invalid={!!error} onChange={onChange} className="min-w-0 flex-1" />
        <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" disabled={disabled} onClick={onAdd}>
          <Plus aria-hidden strokeWidth={1.5} />
          Add sub brand
        </Button>
      </div>
    </FormField>
  );
}
