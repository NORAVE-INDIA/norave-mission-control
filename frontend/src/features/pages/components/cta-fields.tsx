"use client";

import { useId } from "react";

import { StoreLinkField } from "@/components/shared/store-link-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { Input } from "@/components/ui/input";

import { LIMITS } from "../lib/sections";

type Props = { label: string; href: string; errors: { label?: string; href?: string; both?: string }; disabled: boolean; onChange: (patch: { ctaLabel?: string; ctaHref?: string }) => void };

const INPUT = "h-11 text-base sm:h-9 sm:text-sm";

/** The button of a section: its text and where it goes. Both or neither; the same link rules as the home page button. */
export function CtaFields({ label, href, errors, disabled, onChange }: Props) {
  const ids = { label: useId(), href: useId() };
  return (
    <div className="grid gap-4 sm:grid-cols-2">
      <FormField id={ids.label} label="Button text" error={errors.label ?? errors.both} hint={<LetterCount n={label.length} max={LIMITS.ctaLabel} />}>
        <Input {...fieldProps(ids.label, errors.label ?? errors.both, true)} value={label} disabled={disabled} onChange={(e) => onChange({ ctaLabel: e.target.value })} autoComplete="off" className={INPUT} />
      </FormField>
      <FormField id={ids.href} label="Button link" error={errors.href}>
        <StoreLinkField field={fieldProps(ids.href, errors.href, true)} value={href} disabled={disabled} outside optional onChange={(ctaHref) => onChange({ ctaHref })} />
      </FormField>
    </div>
  );
}
