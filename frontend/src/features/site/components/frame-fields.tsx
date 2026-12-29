"use client";

import { BookOpen, Package, PanelBottom, Search, ShieldCheck, Store, Tag, type LucideIcon } from "lucide-react";
import { createElement, useId } from "react";

import { aiFor } from "@/components/shared/ai-words";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { restoreFor } from "@/components/shared/restore-default";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";

import type { Frame } from "../api/schemas";
import { FRAME_KEYS, frameMax, isSentence, letters, type BrandErrors } from "../lib/brand-form";

type Key = (typeof FRAME_KEYS)[number];

const LABELS: Record<Key, { label: string; hint: string }> = {
  dock_home: { label: "Home button", hint: "Shown on the house button in the dock on phones while it is open, and read aloud. One short word fits best." },
  dock_offers: { label: "Deals button", hint: "Shown on the tag button in the dock while it is open, and read aloud. It opens the pieces on sale." },
  dock_bag: { label: "Bag button", hint: "Shown on the bag button in the dock while it is open, and read aloud with how many pieces are in it." },
  search_label: { label: "Search button", hint: "Shown on the search button in the dock while it is open, and read aloud there and in the top bar." },
  search_placeholder: { label: "Search bar", hint: "The faint words inside the search bar before a shopper types." },
  promise_1: { label: "First promise", hint: "The first promise, on each piece and in the bag." },
  promise_2: { label: "Second promise", hint: "About the size exchange. Shown only where a piece comes in more than one size." },
  promise_3: { label: "Third promise", hint: "About the refund before a piece leaves you." },
  promise_4: { label: "Fourth promise", hint: "About gifts: the note is written at checkout." },
  code_arrived: { label: "A code that came with a link", hint: "Shown after the code, like WALK10, when a shopper arrives through a link that carries one." },
  stock_low: { label: "Few left", hint: "The note on a piece when only a few are left. Both stores." },
  stock_left: { label: "How many left", hint: "Keep {count}, where the store puts the number. Both stores." },
  offer_ends: {
    label: "When an offer ends",
    hint: "Shown only while a sale with an end time runs on a piece. Keep {date}, where the store puts the day and time. Both stores.",
  },
  delivery_1: { label: "First line", hint: "How a piece is packed. No day counts: the page shows the real dates above." },
  delivery_2: { label: "Second line", hint: "When pre-orders leave." },
  delivery_3: { label: "Third line", hint: "How a parcel is tracked. Never a courier's name." },
  delivery_4: { label: "Fourth line", hint: "How refunds are paid back." },
  delivery_read: { label: "Words before the links", hint: "Shown before the links to the shipping and refunds pages in full." },
  preorder_promise: {
    label: "Pre-order promise",
    hint: "Under Reserve yours on a pre-order piece, and at Pay when the bag holds one. Say only what the store does. Both stores.",
  },
  journal_intro: { label: "Line under its title", hint: "What a reader finds there. Search engines show it too. Both stores." },
  search_names: {
    label: "Other names for a piece",
    hint: "What shoppers type when the store calls it something else. Write the piece, a colon, then its names, with ; before the next piece. A name works once the store sells that piece. Both stores.",
  },
};

/** The words in the order the new store shows them, each group under its own heading so the card reads at a glance. */
const GROUPS: { title: string; icon: LucideIcon; keys: readonly Key[]; wide?: boolean }[] = [
  { title: "Dock and search", icon: PanelBottom, keys: ["dock_home", "dock_offers", "dock_bag", "search_label", "search_placeholder"] },
  { title: "Search", icon: Search, keys: ["search_names"], wide: true },
  { title: "Promises", icon: Store, keys: ["promise_1", "promise_2", "promise_3", "promise_4", "code_arrived"] },
  { title: "Notes on a piece", icon: Tag, keys: ["stock_low", "stock_left", "offer_ends"] },
  // Whole sentences, one to a row so the words already there show in full.
  { title: "Product page, Delivery and returns", icon: Package, keys: ["delivery_1", "delivery_2", "delivery_3", "delivery_4", "delivery_read"], wide: true },
  { title: "Pre-orders", icon: ShieldCheck, keys: ["preorder_promise"], wide: true },
  { title: "Journal", icon: BookOpen, keys: ["journal_intro"], wide: true },
];

type Props = { values: Frame; errors: BrandErrors; disabled: boolean; onChange: (next: Frame) => void; defaults?: Frame; canRestore?: boolean };

/**
 * The new store's dock and search words (Phase 19c), the buttons' spoken names and the search bar's faint words, the
 * promise row under its opening (19d), the notes on a piece both stores show, the product page's Delivery and
 * returns lines (19f2), the pre-order promise (U6) and the Journal's line (R5).
 */
export function FrameFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const base = useId();
  const set = (k: string, v: string) => onChange({ ...values, [k]: v });
  const r = restoreFor(defaults, values, set, { canRestore, disabled, blankIsDefault: true });
  const a = aiFor("site", values, set, { canEdit: canRestore, disabled });
  return (
    <div className="grid gap-5">
      {GROUPS.map((g) => (
        <fieldset key={g.title} className={cn("grid gap-5 border-t border-border pt-4 first:border-t-0 first:pt-0", !g.wide && "sm:grid-cols-2")}>
          <legend className="float-left flex w-full items-center gap-2 pb-1 text-[0.65rem] tracking-label text-muted-foreground uppercase col-span-full">
            {createElement(g.icon, { "aria-hidden": true, className: "size-3.5 shrink-0", strokeWidth: 1.5 })}
            {g.title}
          </legend>
          {g.keys.map((k) => {
            const id = `${base}-${k}`;
            const err = errors[`frame.${k}`];
            return (
              <FormField key={k} id={id} restore={r(k)} ai={k === "search_names" ? undefined : a(k, `site.frame.${k}`)} label={LABELS[k].label} error={err} hint={<>{LABELS[k].hint} {letters(values[k])} of {frameMax(k)}</>}>
                {isSentence(k) ? (
                  // A whole sentence, so its box shows it in full, on a phone too; a typed line break becomes a space, as the store shows one line.
                  <Textarea {...fieldProps(id, err, true)} data-site-field={`frame.${k}`} value={values[k]} disabled={disabled} placeholder={defaults?.[k]} rows={frameMax(k) > 160 ? 5 : frameMax(k) > 120 ? 3 : 2} onChange={(e) => set(k, e.target.value.replace(/\s*\n\s*/g, " "))} className="min-h-16 text-base sm:text-sm" />
                ) : (
                  <Input {...fieldProps(id, err, true)} data-site-field={`frame.${k}`} value={values[k]} disabled={disabled} placeholder={defaults?.[k]} onChange={(e) => set(k, e.target.value)} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
                )}
              </FormField>
            );
          })}
        </fieldset>
      ))}
      <p className="text-sm text-muted-foreground">Only the new store uses these, apart from the three piece notes, the pre-order promise, the other names and the Journal&apos;s line. Leave a box empty to use the words shown faintly inside it.</p>
    </div>
  );
}
