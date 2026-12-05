"use client";

import { Plus, Share2, X } from "lucide-react";
import { useId } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { aiFor } from "@/components/shared/ai-words";
import { restoreFor } from "@/components/shared/restore-default";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { checkMarkdown } from "@/lib/markdown";

import { FOOTER_LIMITS, NETWORKS, newKey, type FooterErrors, type FooterSocialValue, type FooterValues } from "../lib/footer-form";
import { FooterColumns } from "./footer-columns";

const NETWORK_ITEMS = NETWORKS.map((n) => ({ value: n.value, label: n.label }));

function SocialRow({ row, index, error, disabled, onChange, onRemove }: { row: FooterSocialValue; index: number; error?: string; disabled: boolean; onChange: (next: FooterSocialValue) => void; onRemove: () => void }) {
  const ids = { network: useId(), href: useId() };
  const name = NETWORKS.find((n) => n.value === row.network)?.label ?? "social link";
  return (
    <li className="grid gap-2 border-b border-border py-3 last:border-b-0 @md:grid-cols-[10rem_minmax(0,1fr)_auto] @md:items-start">
      <PxSelect id={ids.network} label={`Network of social link ${index + 1}`} value={row.network} onChange={(network) => onChange({ ...row, network })} items={NETWORK_ITEMS} disabled={disabled} invalid={!!error} className="h-11 w-full sm:h-9" />
      <div className="grid gap-1">
        <Input
          {...fieldProps(ids.href, error)}
          aria-label={`Address of the ${name} page`}
          value={row.href}
          disabled={disabled}
          placeholder="https://www.instagram.com/norave.india"
          onChange={(e) => onChange({ ...row, href: e.target.value })}
          autoComplete="off"
          inputMode="url"
          className="h-11 text-base sm:h-9 sm:text-sm"
        />
        {error ? (
          <p id={`${ids.href}-error`} className="text-xs text-danger">
            {error}
          </p>
        ) : null}
      </div>
      <Button type="button" variant="ghost" size="icon" className="size-11 justify-self-end sm:size-9" disabled={disabled} onClick={onRemove} aria-label={`Remove the ${name} link`}>
        <X aria-hidden strokeWidth={1.5} />
      </Button>
    </li>
  );
}

type Props = { values: FooterValues; errors: FooterErrors; disabled: boolean; onChange: (next: FooterValues) => void; defaults?: { note: string }; canRestore?: boolean };

/** The footer: the note line, the social links and the columns of links. */
export function FooterFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const noteId = useId();
  const r = restoreFor(defaults, values, (k, v) => onChange({ ...values, [k]: v }), { canRestore, disabled });
  const a = aiFor("site", values, (k, v) => onChange({ ...values, [k]: v }), { canEdit: canRestore, disabled });
  const noteLetters = checkMarkdown(values.note, "text").visible;
  const unused = NETWORKS.find((n) => !values.social.some((s) => s.network === n.value));
  const setSocial = (i: number, next: FooterSocialValue) => onChange({ ...values, social: values.social.map((s, j) => (j === i ? next : s)) });
  return (
    <div className="grid gap-6">
      <FormField
        id={noteId}
        restore={r("note")} ai={a("note", "site.footer.note")}
        label="Note"
        error={errors["footer.note"]}
        hint={
          <span className={noteLetters > FOOTER_LIMITS.note ? "text-danger tabular-nums" : "tabular-nums"}>
            {noteLetters} of {FOOTER_LIMITS.note}
          </span>
        }
      >
        <MarkdownEditor kind="text" name="note" field={fieldProps(noteId, errors["footer.note"], true)} dataField="footer" value={values.note} disabled={disabled} rows={3} placeholder={defaults?.note ?? "Western wear, made slowly and finished by hand."} onChange={(note) => onChange({ ...values, note })} />
      </FormField>
      <div className="grid gap-2">
        <div>
          <h3 className="flex items-center gap-2 text-sm font-medium text-foreground"><TitleIcon icon={Share2} />Social links</h3>
          <p className="text-xs text-pretty text-muted-foreground">Each link must go to that network&apos;s own site.</p>
        </div>
        {errors["footer.social"] ? <p className="text-xs text-danger">{errors["footer.social"]}</p> : null}
        {values.social.length > 0 ? (
          <ul aria-label="Social links" className="@container border-y border-border">
            {values.social.map((s, i) => (
              <SocialRow key={s.key} row={s} index={i} error={errors[`footer.social.${i}`]} disabled={disabled} onChange={(next) => setSocial(i, next)} onRemove={() => onChange({ ...values, social: values.social.filter((x) => x.key !== s.key) })} />
            ))}
          </ul>
        ) : null}
        <Button
          type="button"
          variant="outline"
          className="h-11 justify-self-start px-3 sm:h-9"
          disabled={disabled || !unused || values.social.length >= FOOTER_LIMITS.social}
          onClick={() => unused && onChange({ ...values, social: [...values.social, { key: newKey(), network: unused.value, href: "" }] })}
        >
          <Plus aria-hidden strokeWidth={1.5} />
          Add a social link
        </Button>
      </div>
      <FooterColumns columns={values.columns} errors={errors} disabled={disabled} onChange={(columns) => onChange({ ...values, columns })} />
    </div>
  );
}
