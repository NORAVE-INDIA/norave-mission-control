"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { aiFor } from "@/components/shared/ai-words";
import { restoreFor } from "@/components/shared/restore-default";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Input } from "@/components/ui/input";
import { checkMarkdown } from "@/lib/markdown";

import { checkoutMax, isCheckoutMarkdown, type CheckoutErrors, type CheckoutKey, type CheckoutValues } from "../lib/checkout-form";

type Props = { values: CheckoutValues; errors: CheckoutErrors; disabled: boolean; onChange: (next: CheckoutValues) => void; defaults?: CheckoutValues; canRestore?: boolean };

/** One word box of the checkout card: a plain line, or Markdown for the lines shoppers read as sentences. */
function WordField({ k, label, values, errors, disabled, onChange, defaults, canRestore = false }: Props & { k: CheckoutKey; label: string }) {
  const id = useId();
  const restore = restoreFor(defaults, values, (key, v) => onChange({ ...values, [key]: v }), { canRestore, disabled, blankIsDefault: true })(k);
  const server = k === "lede" ? "site.checkout.lede" : k.endsWith("_title") ? "site.checkout.title" : k.endsWith("_line") && k !== "pay_line" && k !== "gift_line" ? "site.checkout.line" : "site.checkout.closing";
  const ai = aiFor("site", values, (key, v) => onChange({ ...values, [key]: v }), { canEdit: canRestore, disabled })(k, server);
  const error = errors[`checkout.${k}`];
  const max = checkoutMax(k);
  const value = values[k];
  const set = (v: string) => onChange({ ...values, [k]: v });
  if (isCheckoutMarkdown(k)) {
    const letters = checkMarkdown(value, "text").visible;
    return (
      <FormField id={id} restore={restore} ai={ai} label={label} error={error} hint={<span className={letters > max ? "text-danger tabular-nums" : "tabular-nums"}>{letters} of {max}</span>}>
        <MarkdownEditor kind="text" name="line" field={fieldProps(id, error, true)} dataField={`checkout-${k}`} value={value} disabled={disabled} rows={2} placeholder={defaults?.[k]} onChange={set} />
      </FormField>
    );
  }
  return (
    <FormField id={id} restore={restore} ai={ai} label={label} error={error} hint={`${value.trim().length} of ${max}`}>
      <Input {...fieldProps(id, error, true)} data-site-field={`checkout-${k}`} value={value} disabled={disabled} placeholder={defaults?.[k]} onChange={(e) => set(e.target.value)} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
    </FormField>
  );
}

/** The checkout words: the line under the title, the three reassurances beside Pay, the line under Pay, the line under This is a gift and the closing line. */
export function CheckoutFields(props: Props) {
  return (
    <div className="grid gap-5">
      <WordField {...props} k="lede" label="Line under the title" />
      {([1, 2, 3] as const).map((n) => (
        <fieldset key={n} className="grid gap-4 border-t border-border pt-4 sm:grid-cols-2">
          <legend className="sr-only">Reassurance {n}</legend>
          <WordField {...props} k={`note${n}_title`} label={`Reassurance ${n}, title`} />
          <WordField {...props} k={`note${n}_line`} label={`Reassurance ${n}, line`} />
        </fieldset>
      ))}
      <WordField {...props} k="pay_line" label="Line under Pay" />
      <WordField {...props} k="gift_line" label="Line under This is a gift" />
      <WordField {...props} k="closing" label="Closing line under the order" />
      <p className="text-sm text-muted-foreground">Leave a box empty to use the words the store already has, shown faintly inside it.</p>
    </div>
  );
}
