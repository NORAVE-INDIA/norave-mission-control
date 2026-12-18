"use client";

import { X } from "lucide-react";
import { memo, useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { StoreLinkField } from "@/components/shared/store-link-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";

import type { FooterErrors, FooterLinkValue } from "../lib/footer-form";

const FIELD = "h-11 text-base sm:h-9 sm:text-sm";

export type LinkProps = { link: FooterLinkValue; field: string; errors: FooterErrors; disabled: boolean; onChange: (next: FooterLinkValue) => void; onRemove: () => void };

/**
 * One link of a footer column or of the menu: its text, where it goes and whether it shows on the store yet. Errors
 * are keyed by the server's field names under `field` (for example footer.columns.0.links.2 or nav.1). A new link
 * takes the cursor; picking its page fills empty link text with the page's name and switches the new link on.
 */
export const LinkRow = memo(function LinkRow({ link, field, errors, disabled, onChange, onRemove }: LinkProps) {
  const ids = { label: useId(), href: useId(), on: useId() };
  const name = link.label.trim() || "this link";
  return (
    <div className="@container grid min-w-0 flex-1 gap-2">
      <div className="grid gap-3 @md:grid-cols-[minmax(0,1fr)_minmax(0,1.6fr)]">
        <FormField id={ids.label} label="Link text" error={errors[`${field}.label`]}>
          {/* Only a just added link is empty: a saved one always has text and a page. The margin keeps it clear of the save bar. */}
          <Input {...fieldProps(ids.label, errors[`${field}.label`])} value={link.label} disabled={disabled} autoFocus={!link.label && !link.href} onChange={(e) => onChange({ ...link, label: e.target.value })} autoComplete="off" className={`${FIELD} scroll-mb-48`} />
        </FormField>
        <FormField id={ids.href} label="Goes to" error={errors[`${field}.href`]}>
          <StoreLinkField field={fieldProps(ids.href, errors[`${field}.href`])} value={link.href} disabled={disabled} outside onChange={(href, label) => onChange({ ...link, href, label: link.label.trim() || !label ? link.label : label, on: link.href ? link.on : true })} />
        </FormField>
      </div>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <Switch id={ids.on} checked={link.on} disabled={disabled} onCheckedChange={(on) => onChange({ ...link, on })} aria-label={`Show ${name} on the store`} />
        <label htmlFor={ids.on} className="min-w-0 flex-1 basis-32 text-sm text-pretty text-muted-foreground">
          {link.on ? "Shown on the store" : "Hidden from shoppers"}
        </label>
        <Button type="button" variant="ghost" className="ml-auto h-11 px-3 sm:h-9" disabled={disabled} onClick={onRemove} aria-label={`Remove ${name}`}>
          <X aria-hidden strokeWidth={1.5} />
          Remove
        </Button>
      </div>
    </div>
  );
});
