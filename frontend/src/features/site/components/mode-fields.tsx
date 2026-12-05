"use client";

import { useId } from "react";
import { Hourglass, Store, Wrench, type LucideIcon } from "lucide-react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { aiFor } from "@/components/shared/ai-words";
import { restoreFor } from "@/components/shared/restore-default";
import { LetterCount } from "@/components/shared/letter-count";
import { Markdown, MarkdownLine } from "@/components/shared/markdown";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { checkMarkdown } from "@/lib/markdown";

import type { BrandErrors } from "../lib/brand-form";
import { MODE_MAX, type ModeState, type ModeValues } from "../lib/mode-form";

type Props = {
  values: ModeValues;
  errors: BrandErrors;
  disabled: boolean;
  onChange: (next: ModeValues) => void;
  /** The closed page's default words by mode. */
  defaults?: Record<string, { title: string; body: string }>;
  canRestore?: boolean;
};

const STATES = [
  { value: "open", label: "Open", icon: Store },
  { value: "coming_soon", label: "Opening soon", icon: Hourglass },
  { value: "maintenance", label: "Back shortly", icon: Wrench },
] as const satisfies readonly { value: ModeState; label: string; icon: LucideIcon }[];

/** The small line above the closed page's headline, as the store shows it. */
const EYEBROW: Record<ModeState, string> = { open: "", coming_soon: "Opening soon", maintenance: "Back shortly" };

/** Whether shoppers see the store, and the page they see while it is not open. */
export function ModeFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  // The default words follow the mode chosen: opening soon and back shortly say different things.
  const r = restoreFor(defaults?.[values.state], values, (k, v) => onChange({ ...values, [k]: v }), { canRestore, disabled });
  const a = aiFor("site", values, (k, v) => onChange({ ...values, [k]: v }), { canEdit: canRestore, disabled });
  const ids = { title: useId(), body: useId() };
  const closed = values.state !== "open";
  return (
    <div className="@container grid gap-5">
      <div data-site-field="modeState" tabIndex={-1} className="grid gap-2 outline-none">
        <ChoiceToggle label="Store mode" options={STATES} value={values.state} disabled={disabled} onChange={(state) => onChange({ ...values, state })} className="grid-cols-3" />
        <p className="text-xs text-pretty text-muted-foreground">
          {closed ? "Shoppers see only the page below, and search engines are asked not to list the store." : "Shoppers see the whole store. The words below are kept for the next time it closes."}
        </p>
        {errors["mode.state"] ? <p className="text-sm text-danger">{errors["mode.state"]}</p> : null}
      </div>
      <div className="grid gap-5 @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div className="grid content-start gap-5">
          <FormField id={ids.title} restore={r("title")} ai={a("title", "site.mode.title")} label="Closed page headline" error={errors["mode.title"]} hint={<LetterCount n={checkMarkdown(values.title, "line").visible} max={MODE_MAX.title} />}>
            <MarkdownEditor kind="line" name="the closed page headline" field={fieldProps(ids.title, errors["mode.title"], true)} dataField="modeTitle" value={values.title} disabled={disabled} placeholder="We are getting everything ready." onChange={(title) => onChange({ ...values, title })} />
          </FormField>
          <FormField id={ids.body} restore={r("body")} ai={a("body", "site.mode.body")} label="Closed page message" error={errors["mode.body"]} hint={<>Optional. <LetterCount n={checkMarkdown(values.body, "text").visible} max={MODE_MAX.body} /></>}>
            <MarkdownEditor kind="text" name="the closed page message" field={fieldProps(ids.body, errors["mode.body"], true)} dataField="modeBody" value={values.body} disabled={disabled} rows={3} placeholder="The store opens here soon. Please check back shortly." onChange={(body) => onChange({ ...values, body })} />
          </FormField>
        </div>
        <section aria-label="Closed page preview" data-testid="mode-preview" className="grid min-h-48 content-center justify-items-center gap-3 border border-border bg-background p-6 text-center">
          {closed ? (
            <>
              <p className="text-[0.6875rem] tracking-[0.22em] text-muted-foreground uppercase">{EYEBROW[values.state]}</p>
              <p className="font-display text-2xl leading-tight text-balance text-foreground">{values.title.trim() ? <MarkdownLine text={values.title} /> : "Your headline"}</p>
              {values.body.trim() ? <Markdown text={values.body} className="max-w-sm text-sm text-pretty text-muted-foreground" /> : null}
            </>
          ) : (
            <p className="max-w-xs text-sm text-pretty text-muted-foreground">The store is open. Pick opening soon or back shortly to see the page shoppers would get.</p>
          )}
        </section>
      </div>
    </div>
  );
}
