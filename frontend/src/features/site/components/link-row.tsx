"use client";

import { X } from "lucide-react";
import { memo, useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";

import type { FooterErrors, FooterLinkValue } from "../lib/footer-form";

const FIELD = "h-11 text-base sm:h-9 sm:text-sm";

export type LinkProps = { link: FooterLinkValue; field: string; errors: FooterErrors; disabled: boolean; onChange: (next: FooterLinkValue) => void; onRemove: () => void };

/**
 * One link of a footer column or of the menu: its text, where it goes and whether it shows on the store yet. Errors
 * are keyed by the server's field names under `field` (for example footer.columns.0.links.2 or nav.1).
 */
export const LinkRow = memo(function LinkRow({ link, field, errors, disabled, onChange, onRemove }: LinkProps) {
  const ids = { label: useId(), href: useId(), on: useId() };
  const name = link.label.trim() || "this link";
  return (
    <div className="@container grid min-w-0 flex-1 gap-2">
      <div className="grid gap-3 @md:grid-cols-[minmax(0,1fr)_minmax(0,1.6fr)]">
        <FormField id={ids.label} label="Link text" error={errors[`${field}.label`]}>
          <Input {...fieldProps(ids.label, errors[`${field}.label`])} value={link.label} disabled={disabled} onChange={(e) => onChange({ ...link, label: e.target.value })} autoComplete="off" className={FIELD} />
        </FormField>
        <FormField id={ids.href} label="Goes to" error={errors[`${field}.href`]}>
          <Input {...fieldProps(ids.href, errors[`${field}.href`])} value={link.href} disabled={disabled} placeholder="/products/classic-leather-belt" onChange={(e) => onChange({ ...link, href: e.target.value })} autoComplete="off" inputMode="url" className={FIELD} />
        </FormField>
      </div>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <Switch id={ids.on} checked={link.on} disabled={disabled} onCheckedChange={(on) => onChange({ ...link, on })} aria-label={`Show ${name} on the store`} />
        <label htmlFor={ids.on} className="min-w-0 flex-1 basis-32 text-sm text-pretty text-muted-foreground">
          {link.on ? "Shown on the store" : "Hidden until its page is on the store"}
        </label>
        <Button type="button" variant="ghost" className="ml-auto h-11 px-3 sm:h-9" disabled={disabled} onClick={onRemove} aria-label={`Remove ${name}`}>
          <X aria-hidden strokeWidth={1.5} />
          Remove
        </Button>
      </div>
    </div>
  );
});
