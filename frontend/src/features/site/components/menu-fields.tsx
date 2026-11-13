"use client";

import { Plus } from "lucide-react";

import { SortableList } from "@/components/shared/sortable-list";
import { Button } from "@/components/ui/button";

import { newKey } from "../lib/footer-form";
import { MENU_LIMITS, type MenuErrors, type MenuValues } from "../lib/menu-form";
import { LinkRow } from "./link-row";

type Props = { values: MenuValues; errors: MenuErrors; disabled: boolean; onChange: (next: MenuValues) => void };

/**
 * The menu across the top of every store page, in order. A new link starts switched off, so a page that is not on
 * the store yet can wait in the menu without leading anywhere.
 */
export function MenuFields({ values, errors, disabled, onChange }: Props) {
  const setLink = (i: number, next: MenuValues[number]) => onChange(values.map((l, j) => (j === i ? next : l)));
  return (
    <div className="grid gap-3">
      <p className="text-xs text-pretty text-muted-foreground">A link that is off waits until its page is on the store. Shoppers only see links that are on, in this order.</p>
      {errors.nav ? <p className="text-xs text-danger">{errors.nav}</p> : null}
      {values.length > 0 ? (
        <SortableList
          items={values}
          getId={(l) => l.key}
          getLabel={(l) => l.label.trim() || "link"}
          label="Menu links, in order"
          layout="stacked"
          disabled={disabled}
          onReorder={(keys) => onChange(keys.flatMap((k) => values.filter((l) => l.key === k)))}
          renderItem={(l, i) => <LinkRow link={l} field={`nav.${i}`} errors={errors} disabled={disabled} onChange={(next) => setLink(i, next)} onRemove={() => onChange(values.filter((x) => x.key !== l.key))} />}
        />
      ) : (
        <p className="text-sm text-muted-foreground">No links yet. The store shows only the wordmark at the top.</p>
      )}
      <Button
        type="button"
        variant="outline"
        className="h-11 justify-self-start px-3 sm:h-9"
        disabled={disabled || values.length >= MENU_LIMITS.links}
        onClick={() => onChange([...values, { key: newKey(), label: "", href: "", on: false }])}
      >
        <Plus aria-hidden strokeWidth={1.5} />
        Add a link
      </Button>
    </div>
  );
}
