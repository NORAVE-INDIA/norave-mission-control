"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { aiFor } from "@/components/shared/ai-words";
import { restoreFor } from "@/components/shared/restore-default";
import { LetterCount } from "@/components/shared/letter-count";
import { Input } from "@/components/ui/input";

import { BRAND_MAX, letters, type BrandErrors, type BrandValues } from "../lib/brand-form";

type Props = { values: BrandValues; errors: BrandErrors; disabled: boolean; onChange: (next: BrandValues) => void };
type BrandProps = Props & { defaults?: { name: string; tagline: string }; canRestore?: boolean };

const INPUT = "h-11 text-base sm:h-9 sm:text-sm";

/** The store's name and the small line under its wordmark. */
export function BrandFields({ values, errors, disabled, onChange, defaults, canRestore = false }: BrandProps) {
  const ids = { name: useId(), tagline: useId() };
  const r = restoreFor(defaults, values, (k, v) => onChange({ ...values, [k]: v }), { canRestore, disabled });
  const a = aiFor("site", values, (k, v) => onChange({ ...values, [k]: v }), { canEdit: canRestore, disabled });
  return (
    <div className="@container">
      <div className="grid gap-5 @md:grid-cols-2">
        <FormField id={ids.name} restore={r("name")} label="Store name" error={errors["brand.name"]} hint={<LetterCount n={letters(values.name)} max={BRAND_MAX.name} />}>
          <Input {...fieldProps(ids.name, errors["brand.name"], true)} data-site-field="brandName" value={values.name} disabled={disabled} placeholder="NORAVÉ" onChange={(e) => onChange({ ...values, name: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
        <FormField id={ids.tagline} restore={r("tagline")} ai={a("tagline", "site.brand.tagline")} label="Line under the name" error={errors["brand.tagline"]} hint={<LetterCount n={letters(values.tagline)} max={BRAND_MAX.tagline} />}>
          <Input {...fieldProps(ids.tagline, errors["brand.tagline"], true)} value={values.tagline} disabled={disabled} placeholder="ESTD 2026" onChange={(e) => onChange({ ...values, tagline: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
      </div>
    </div>
  );
}

/** Customer care, then the grievance officer, as the store's contact page shows them. */
export function ContactFields({ values, errors, disabled, onChange }: Props) {
  const ids = { care: useId(), officer: useId(), email: useId(), phone: useId(), hours: useId(), gName: useId(), gRole: useId(), gEmail: useId(), gPhone: useId() };
  const officer = (patch: Partial<BrandValues["officer"]>) => onChange({ ...values, officer: { ...values.officer, ...patch } });
  return (
    <div className="@container grid gap-6">
      <div role="group" aria-labelledby={ids.care} className="grid gap-5 @md:grid-cols-2">
        <p id={ids.care} className="text-sm font-medium text-foreground @md:col-span-2">Customer care</p>
        <FormField id={ids.email} label="Email" error={errors["contact.email"]}>
          <Input {...fieldProps(ids.email, errors["contact.email"])} data-site-field="contactEmail" type="email" inputMode="email" value={values.email} disabled={disabled} placeholder="care@example.com" onChange={(e) => onChange({ ...values, email: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
        <FormField id={ids.phone} label="Phone" error={errors["contact.phone"]} hint="Optional">
          <Input {...fieldProps(ids.phone, errors["contact.phone"], true)} type="tel" inputMode="tel" value={values.phone} disabled={disabled} placeholder="+91 98765 43210" onChange={(e) => onChange({ ...values, phone: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
        <FormField id={ids.hours} label="Hours" error={errors["contact.hours"]} hint="Optional. When shoppers hear back, in plain words." className="@md:col-span-2">
          <Input {...fieldProps(ids.hours, errors["contact.hours"], true)} value={values.hours} disabled={disabled} placeholder="Monday to Saturday, 10 AM to 6 PM IST" onChange={(e) => onChange({ ...values, hours: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
      </div>
      <div role="group" aria-labelledby={ids.officer} className="grid gap-5 border-t border-border pt-5 @md:grid-cols-2">
        <div className="grid gap-0.5 @md:col-span-2">
          <p id={ids.officer} className="text-sm font-medium text-foreground">Grievance officer</p>
          <p className="text-xs text-pretty text-muted-foreground">The person who handles complaints. The e-commerce rules ask every online seller to name one on the store.</p>
        </div>
        <FormField id={ids.gName} label="Name" error={errors["contact.grievance.name"]}>
          <Input {...fieldProps(ids.gName, errors["contact.grievance.name"])} data-site-field="grievanceName" value={values.officer.name} disabled={disabled} onChange={(e) => officer({ name: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
        <FormField id={ids.gRole} label="Designation" error={errors["contact.grievance.designation"]}>
          <Input {...fieldProps(ids.gRole, errors["contact.grievance.designation"])} value={values.officer.designation} disabled={disabled} placeholder="Proprietor" onChange={(e) => officer({ designation: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
        <FormField id={ids.gEmail} label="Email" error={errors["contact.grievance.email"]}>
          <Input {...fieldProps(ids.gEmail, errors["contact.grievance.email"])} data-site-field="grievanceEmail" type="email" inputMode="email" value={values.officer.email} disabled={disabled} onChange={(e) => officer({ email: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
        <FormField id={ids.gPhone} label="Phone" error={errors["contact.grievance.phone"]} hint="Optional">
          <Input {...fieldProps(ids.gPhone, errors["contact.grievance.phone"], true)} type="tel" inputMode="tel" value={values.officer.phone} disabled={disabled} onChange={(e) => officer({ phone: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
      </div>
    </div>
  );
}
