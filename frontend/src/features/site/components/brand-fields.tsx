"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { aiFor } from "@/components/shared/ai-words";
import { RestoreDefault, restoreFor } from "@/components/shared/restore-default";
import { QuestionsField } from "@/components/shared/questions-field";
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

/** One question a line, for comparing lists and showing one whole. */
const asText = (list: BrandValues["questions"]) => list.map((q) => `${q.question.trim()}\n${q.answer.trim()}`).join("\n\n");

type ContactProps = Props & { defaults?: { questions: BrandValues["questions"] }; canRestore?: boolean };

/** Customer care, then the questions, as the store's contact page shows them. */
export function ContactFields({ values, errors, disabled, onChange, defaults, canRestore = false }: ContactProps) {
  const ids = { care: useId(), questions: useId(), email: useId(), phone: useId(), hours: useId() };
  return (
    <div className="@container grid gap-6">
      <div role="group" aria-labelledby={ids.care} className="grid gap-5 @md:grid-cols-2">
        <p id={ids.care} className="text-sm font-medium text-foreground @md:col-span-2">Customer care</p>
        <FormField id={ids.email} label="Email" error={errors["contact.email"]} hint="Questions asked on this page arrive in Complaints. Replies to the store's emails come here.">
          <Input {...fieldProps(ids.email, errors["contact.email"], true)} data-site-field="contactEmail" type="email" inputMode="email" value={values.email} disabled={disabled} placeholder="care@example.com" onChange={(e) => onChange({ ...values, email: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
        <FormField id={ids.phone} label="Phone" error={errors["contact.phone"]} hint="Optional">
          <Input {...fieldProps(ids.phone, errors["contact.phone"], true)} type="tel" inputMode="tel" value={values.phone} disabled={disabled} placeholder="+91 98765 43210" onChange={(e) => onChange({ ...values, phone: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
        <FormField id={ids.hours} label="Hours" error={errors["contact.hours"]} hint="Optional. When shoppers hear back, in plain words." className="@md:col-span-2">
          <Input {...fieldProps(ids.hours, errors["contact.hours"], true)} value={values.hours} disabled={disabled} placeholder="Monday to Saturday, 10 AM to 6 PM IST" onChange={(e) => onChange({ ...values, hours: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
      </div>
      <fieldset disabled={disabled} aria-labelledby={ids.questions} className="grid gap-3 border-t border-border pt-5">
        <div className="grid gap-0.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p id={ids.questions} className="text-sm font-medium text-foreground">Questions shoppers ask</p>
            {canRestore && defaults ? (
              <RestoreDefault label="questions" restore={{ value: asText(defaults.questions), current: asText(values.questions), onRestore: () => onChange({ ...values, questions: defaults.questions }), disabled }} />
            ) : null}
          </div>
          <p className="text-xs text-pretty text-muted-foreground">Shown on the contact page with their answers, above the form to ask one. Search engines read them too.</p>
        </div>
        <QuestionsField value={values.questions} field="contact.questions" errors={errors} onChange={(questions) => onChange({ ...values, questions })} full="Eight questions is the most the page takes." hint={{ question: "When will my order reach me?", answer: "Say it in a sentence or two." }} />
      </fieldset>
    </div>
  );
}
