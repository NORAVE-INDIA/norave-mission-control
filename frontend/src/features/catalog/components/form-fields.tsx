"use client";

import { useId } from "react";
import { Controller, useFormContext, type FieldValues, type Path } from "react-hook-form";

import { useSession } from "@/features/auth/components/session-provider";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PxSelect, type SelectOption as Option } from "@/components/shared/px-select";
import { PriceInput } from "@/components/shared/price-input";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { paiseToInput, parseRupees } from "@/lib/money";
import { cn } from "@/lib/utils";

/** Shared by every field: the key in the form, its label and a line of help. `T` is the form's values (a product, a collection). */
type Base<T extends FieldValues> = { name: Path<T>; label: string; hint?: React.ReactNode; disabled?: boolean; className?: string };

/** The form this field belongs to, for its Controller. */
function useControl<T extends FieldValues>() {
  return useFormContext<T>().control;
}

/** "123 of 5,000", turning red past the limit. */
function Counter({ length, max }: { length: number; max: number }) {
  return (
    <span className={cn("tabular-nums", length > max ? "text-danger" : "text-muted-foreground")}>
      {length.toLocaleString("en-IN")} of {max.toLocaleString("en-IN")}
    </span>
  );
}

/** The help line under a field: the hint on the left, the counter on the right. */
function helpLine(hint: React.ReactNode, counter: number | undefined, length: number) {
  if (!hint && !counter) return undefined;
  return (
    <span className="flex flex-wrap justify-between gap-x-3">
      {hint ? <span>{hint}</span> : <span />}
      {counter ? <Counter length={length} max={counter} /> : null}
    </span>
  );
}

type TextFieldProps<T extends FieldValues> = Base<T> & { counter?: number; inputMode?: "text" | "numeric" | "tel" | "email"; type?: "text" | "email" | "tel"; placeholder?: string; upper?: boolean };

export function TextField<T extends FieldValues>({ name, label, hint, counter, inputMode, type = "text", placeholder, upper, disabled, className }: TextFieldProps<T>) {
  const id = useId();
  return (
    <Controller
      control={useControl<T>()}
      name={name}
      render={({ field, fieldState }) => (
        <FormField id={id} label={label} error={fieldState.error?.message} hint={helpLine(hint, counter, String(field.value ?? "").length)} className={className}>
          <Input
            {...fieldProps(id, fieldState.error?.message, !!(counter || hint))}
            ref={field.ref}
            name={field.name}
            type={type}
            inputMode={inputMode}
            placeholder={placeholder}
            autoComplete="off"
            disabled={disabled}
            value={String(field.value ?? "")}
            onBlur={field.onBlur}
            onChange={(e) => field.onChange(upper ? e.target.value.toUpperCase() : e.target.value)}
            className="h-11 text-base sm:h-9 sm:text-sm"
          />
        </FormField>
      )}
    />
  );
}

export function TextAreaField<T extends FieldValues>({ name, label, hint, counter, disabled, className, rows = 4, aiField }: Base<T> & { counter?: number; rows?: number; aiField?: string }) {
  const id = useId();
  // AI help (Phase D, De) for people who edit the catalog, on fields the server knows by aiField.
  const editor = useSession().can("catalog.manage");
  return (
    <Controller
      control={useControl<T>()}
      name={name}
      render={({ field, fieldState }) => (
        <FormField
          id={id}
          label={label}
          error={fieldState.error?.message}
          hint={helpLine(hint, counter, String(field.value ?? "").length)}
          className={className}
          ai={aiField && editor ? { field: aiField, value: String(field.value ?? ""), onChange: field.onChange, disabled } : undefined}
        >
          <Textarea {...fieldProps(id, fieldState.error?.message, !!(counter || hint))} ref={field.ref} name={field.name} rows={rows} disabled={disabled} value={String(field.value ?? "")} onBlur={field.onBlur} onChange={field.onChange} className="text-base sm:text-sm" />
        </FormField>
      )}
    />
  );
}

export function SelectField<T extends FieldValues>({ name, label, hint, items, placeholder, disabled, className }: Base<T> & { items: readonly Option[]; placeholder?: string }) {
  const id = useId();
  return (
    <Controller
      control={useControl<T>()}
      name={name}
      render={({ field, fieldState }) => (
        <FormField id={id} label={label} error={fieldState.error?.message} hint={hint} className={className}>
          <PxSelect id={id} value={String(field.value ?? "")} items={items} placeholder={placeholder} disabled={disabled} invalid={!!fieldState.error} describedBy={fieldProps(id, fieldState.error?.message, !!hint)["aria-describedby"]} onChange={field.onChange} />
        </FormField>
      )}
    />
  );
}

/** A rupees field whose form value is the text "2500" and whose price box shows ₹2,500. */
export function PriceField<T extends FieldValues>({ name, label, hint, disabled, className }: Base<T>) {
  const id = useId();
  return (
    <Controller
      control={useControl<T>()}
      name={name}
      render={({ field, fieldState }) => (
        <FormField id={id} label={label} error={fieldState.error?.message} hint={hint} className={className}>
          <PriceInput {...fieldProps(id, fieldState.error?.message, !!hint)} disabled={disabled} value={parseRupees(String(field.value ?? ""))} onBlur={field.onBlur} onChange={(p) => field.onChange(p === null ? "" : paiseToInput(p))} />
        </FormField>
      )}
    />
  );
}
