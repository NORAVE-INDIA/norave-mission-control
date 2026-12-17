"use client";

import { useId } from "react";

import { aiFor } from "@/components/shared/ai-words";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { restoreFor } from "@/components/shared/restore-default";
import { Input } from "@/components/ui/input";

import type { Frame } from "../api/schemas";
import { FRAME_KEYS, FRAME_MAX, letters, type BrandErrors } from "../lib/brand-form";

type Key = (typeof FRAME_KEYS)[number];

const LABELS: Record<Key, { label: string; hint: string }> = {
  dock_home: { label: "Home button", hint: "Read aloud for the house icon in the dock on phones." },
  dock_offers: { label: "Offers button", hint: "Read aloud for the tag icon in the dock." },
  dock_bag: { label: "Bag button", hint: "Read aloud for the bag icon, followed by how many pieces are in it." },
  search_label: { label: "Search button", hint: "Read aloud for the search icon, in the dock and the top bar." },
  search_placeholder: { label: "Search bar", hint: "The faint words inside the search bar before a shopper types." },
  promise_1: { label: "First promise", hint: "The first line of the promise row under the home page's opening." },
  promise_2: { label: "Second promise", hint: "The second line of the promise row." },
  promise_3: { label: "Third promise", hint: "The third line of the promise row." },
  code_arrived: { label: "A code that came with a link", hint: "Shown after the code, like WALK10, when a shopper arrives through a link that carries one." },
  stock_low: { label: "Few left", hint: "The note on a piece when only a few are left. Both stores." },
  stock_left: { label: "How many left", hint: "Keep {count}, where the store puts the number. Both stores." },
  offer_ends: {
    label: "When an offer ends",
    hint: "Shown only while a sale with an end time runs on a piece. Keep {date}, where the store puts the day and time. Both stores.",
  },
};

type Props = { values: Frame; errors: BrandErrors; disabled: boolean; onChange: (next: Frame) => void; defaults?: Frame; canRestore?: boolean };

/** The new store's dock and search words (Phase 19c), the buttons' spoken names and the search bar's faint words, and the promise row under its opening (19d). */
export function FrameFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const base = useId();
  const set = (k: string, v: string) => onChange({ ...values, [k]: v });
  const r = restoreFor(defaults, values, set, { canRestore, disabled, blankIsDefault: true });
  const a = aiFor("site", values, set, { canEdit: canRestore, disabled });
  return (
    <div className="grid gap-5">
      <div className="grid gap-5 sm:grid-cols-2">
        {FRAME_KEYS.map((k) => {
          const id = `${base}-${k}`;
          const err = errors[`frame.${k}`];
          return (
            <FormField key={k} id={id} restore={r(k)} ai={a(k, `site.frame.${k}`)} label={LABELS[k].label} error={err} hint={<>{LABELS[k].hint} {letters(values[k])} of {FRAME_MAX}</>}>
              <Input {...fieldProps(id, err, true)} data-site-field={`frame.${k}`} value={values[k]} disabled={disabled} placeholder={defaults?.[k]} onChange={(e) => set(k, e.target.value)} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
            </FormField>
          );
        })}
      </div>
      <p className="text-sm text-muted-foreground">Only the new store uses these, apart from the three piece notes. Leave a box empty to use the words shown faintly inside it.</p>
    </div>
  );
}
