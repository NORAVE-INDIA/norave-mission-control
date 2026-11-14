"use client";

import { ArrowRight, Plus, X } from "lucide-react";
import { memo, useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

import { REDIRECT_MAX, newRedirect, type RedirectErrors, type RedirectValue, type RedirectValues } from "../lib/redirect-form";

const FIELD = "h-11 text-base sm:h-9 sm:text-sm";

type RowProps = { row: RedirectValue; index: number; errors: RedirectErrors; disabled: boolean; onChange: (next: RedirectValue) => void; onRemove: () => void };

/** One redirect: the old address, where it now leads, and a way to remove it. */
const RedirectRow = memo(function RedirectRow({ row, index, errors, disabled, onChange, onRemove }: RowProps) {
  const ids = { from: useId(), to: useId() };
  const f = `redirects.${index}`;
  const name = row.from.trim() || "this redirect";
  return (
    <li className="@container grid gap-2 border-b border-border pb-4 last:border-b-0 last:pb-0">
      <div className="grid items-start gap-3 @md:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]">
        <FormField id={ids.from} label="Old address" error={errors[`${f}.from`]}>
          <Input {...fieldProps(ids.from, errors[`${f}.from`])} data-site-field={`redirect${index}`} value={row.from} disabled={disabled} placeholder="/products/old-belt" onChange={(e) => onChange({ ...row, from: e.target.value })} autoComplete="off" inputMode="url" className={FIELD} />
        </FormField>
        <ArrowRight aria-hidden strokeWidth={1.5} className="mt-9 hidden size-4 text-muted-foreground @md:block" />
        <FormField id={ids.to} label="Now goes to" error={errors[`${f}.to`]}>
          <Input {...fieldProps(ids.to, errors[`${f}.to`])} value={row.to} disabled={disabled} placeholder="/products/classic-leather-belt" onChange={(e) => onChange({ ...row, to: e.target.value })} autoComplete="off" inputMode="url" className={FIELD} />
        </FormField>
      </div>
      <Button type="button" variant="ghost" className="h-11 justify-self-end px-3 sm:h-9" disabled={disabled} onClick={onRemove} aria-label={`Remove the redirect from ${name}`}>
        <X aria-hidden strokeWidth={1.5} />
        Remove
      </Button>
    </li>
  );
});

type Props = { values: RedirectValues; errors: RedirectErrors; disabled: boolean; onChange: (next: RedirectValues) => void };

/** Old store addresses and where they now lead, so a renamed product or a removed page never leaves a dead link. */
export function RedirectFields({ values, errors, disabled, onChange }: Props) {
  const set = (i: number, next: RedirectValue) => onChange(values.map((r, j) => (j === i ? next : r)));
  return (
    <div className="grid gap-4">
      {values.length > 0 ? (
        <ul className="grid gap-4">
          {values.map((r, i) => (
            <RedirectRow key={r.key} row={r} index={i} errors={errors} disabled={disabled} onChange={(next) => set(i, next)} onRemove={() => onChange(values.filter((_, j) => j !== i))} />
          ))}
        </ul>
      ) : (
        <p className="text-sm text-pretty text-muted-foreground">No redirects. When a product is renamed or a page is removed, add its old address here so links to it still land somewhere.</p>
      )}
      {errors.redirects ? <p className="text-sm text-danger">{errors.redirects}</p> : null}
      <Button type="button" variant="outline" className="h-11 justify-self-start px-3 sm:h-9" disabled={disabled || values.length >= REDIRECT_MAX} onClick={() => onChange([...values, newRedirect()])}>
        <Plus aria-hidden strokeWidth={1.5} />
        Add a redirect
      </Button>
    </div>
  );
}
