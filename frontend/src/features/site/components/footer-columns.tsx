"use client";

import { Plus, X } from "lucide-react";
import { memo, useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { SortableList } from "@/components/shared/sortable-list";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";

import { FOOTER_LIMITS, newKey, type FooterColumnValue, type FooterErrors, type FooterLinkValue } from "../lib/footer-form";

const FIELD = "h-11 text-base sm:h-9 sm:text-sm";

function byKeys<T extends { key: string }>(list: T[], keys: string[]): T[] {
  return keys.flatMap((k) => list.filter((x) => x.key === k));
}

type LinkProps = { link: FooterLinkValue; field: string; errors: FooterErrors; disabled: boolean; onChange: (next: FooterLinkValue) => void; onRemove: () => void };

/** One link: its text, where it goes and whether it shows on the store yet. */
const LinkRow = memo(function LinkRow({ link, field, errors, disabled, onChange, onRemove }: LinkProps) {
  const ids = { label: useId(), href: useId(), on: useId() };
  const name = link.label.trim() || "this link";
  return (
    <div className="grid min-w-0 flex-1 gap-2">
      <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.6fr)]">
        <FormField id={ids.label} label="Link text" error={errors[`${field}.label`]}>
          <Input {...fieldProps(ids.label, errors[`${field}.label`])} value={link.label} disabled={disabled} onChange={(e) => onChange({ ...link, label: e.target.value })} autoComplete="off" className={FIELD} />
        </FormField>
        <FormField id={ids.href} label="Goes to" error={errors[`${field}.href`]}>
          <Input {...fieldProps(ids.href, errors[`${field}.href`])} value={link.href} disabled={disabled} placeholder="/products/classic-leather-belt" onChange={(e) => onChange({ ...link, href: e.target.value })} autoComplete="off" inputMode="url" className={FIELD} />
        </FormField>
      </div>
      <div className="flex items-center gap-2">
        <Switch id={ids.on} checked={link.on} disabled={disabled} onCheckedChange={(on) => onChange({ ...link, on })} aria-label={`Show ${name} on the store`} />
        <label htmlFor={ids.on} className="text-sm text-muted-foreground">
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

type ColumnProps = { column: FooterColumnValue; index: number; errors: FooterErrors; disabled: boolean; onChange: (next: FooterColumnValue) => void; onRemove: () => void };

/** One column: its heading and its links in order. */
const ColumnEditor = memo(function ColumnEditor({ column, index, errors, disabled, onChange, onRemove }: ColumnProps) {
  const titleId = useId();
  const field = `footer.columns.${index}`;
  const title = column.title.trim() || "this column";
  const removeName = column.title.trim() ? `the column ${column.title.trim()}` : "this column";
  const setLink = (i: number, next: FooterLinkValue) => onChange({ ...column, links: column.links.map((l, j) => (j === i ? next : l)) });
  return (
    <div className="grid min-w-0 flex-1 gap-3 py-1">
      <div className="flex items-end gap-2">
        <FormField id={titleId} label="Heading" error={errors[`${field}.title`]} className="min-w-0 flex-1">
          <Input {...fieldProps(titleId, errors[`${field}.title`])} value={column.title} disabled={disabled} placeholder="Help" onChange={(e) => onChange({ ...column, title: e.target.value })} autoComplete="off" className={FIELD} />
        </FormField>
        <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" disabled={disabled} onClick={onRemove} aria-label={`Remove ${removeName}`}>
          Remove
        </Button>
      </div>
      {errors[`${field}.links`] ? <p className="text-xs text-danger">{errors[`${field}.links`]}</p> : null}
      {column.links.length > 0 ? (
        <SortableList
          items={column.links}
          getId={(l) => l.key}
          getLabel={(l) => l.label.trim() || "link"}
          label={`Links in ${title}, in order`}
          disabled={disabled}
          onReorder={(keys) => onChange({ ...column, links: byKeys(column.links, keys) })}
          renderItem={(l, i) => <LinkRow link={l} field={`${field}.links.${i}`} errors={errors} disabled={disabled} onChange={(next) => setLink(i, next)} onRemove={() => onChange({ ...column, links: column.links.filter((x) => x.key !== l.key) })} />}
        />
      ) : (
        <p className="text-sm text-muted-foreground">No links yet.</p>
      )}
      <Button
        type="button"
        variant="outline"
        className="h-11 justify-self-start px-3 sm:h-9"
        disabled={disabled || column.links.length >= FOOTER_LIMITS.links}
        onClick={() => onChange({ ...column, links: [...column.links, { key: newKey(), label: "", href: "", on: false }] })}
      >
        <Plus aria-hidden strokeWidth={1.5} />
        Add a link
      </Button>
    </div>
  );
});

type Props = { columns: FooterColumnValue[]; errors: FooterErrors; disabled: boolean; onChange: (next: FooterColumnValue[]) => void };

/**
 * The footer's columns of links. A new link starts switched off, so a page that is not on the store yet can
 * wait in the footer without leading anywhere.
 */
export function FooterColumns({ columns, errors, disabled, onChange }: Props) {
  const setColumn = (i: number, next: FooterColumnValue) => onChange(columns.map((c, j) => (j === i ? next : c)));
  return (
    <div className="grid gap-3">
      <div>
        <h3 className="text-sm font-medium text-foreground">Link columns</h3>
        <p className="text-xs text-pretty text-muted-foreground">A link that is off waits until its page is on the store. Shoppers only see links that are on.</p>
      </div>
      {errors["footer.columns"] ? <p className="text-xs text-danger">{errors["footer.columns"]}</p> : null}
      {columns.length > 0 ? (
        <SortableList
          items={columns}
          getId={(c) => c.key}
          getLabel={(c) => c.title.trim() || "column"}
          label="Footer columns, in order"
          disabled={disabled}
          onReorder={(keys) => onChange(byKeys(columns, keys))}
          renderItem={(c, i) => <ColumnEditor column={c} index={i} errors={errors} disabled={disabled} onChange={(next) => setColumn(i, next)} onRemove={() => onChange(columns.filter((x) => x.key !== c.key))} />}
        />
      ) : null}
      <Button
        type="button"
        variant="outline"
        className="h-11 justify-self-start px-3 sm:h-9"
        disabled={disabled || columns.length >= FOOTER_LIMITS.columns}
        onClick={() => onChange([...columns, { key: newKey(), title: "", links: [] }])}
      >
        <Plus aria-hidden strokeWidth={1.5} />
        Add a column
      </Button>
    </div>
  );
}
