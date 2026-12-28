"use client";

import { Check, Copy } from "lucide-react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { RollingNumber } from "@/components/shared/rolling-number";
import { WhenField } from "@/components/shared/when-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { formatPaise } from "@/lib/money";

import type { CodePerson, CodeTarget } from "../api/discounts";
import { priceWithSaving, savingWords } from "../lib/discount";
import { type Draft, MAX, type Saving, WHOS, type Who, codeText, shown, whole } from "../lib/discount-draft";
import { OfferedSwitch } from "./offered-switch";
import { SavingsList } from "./savings-list";
import { ShopperChoices } from "./shopper-choices";


type Props = {
  draft: Draft;
  who: Who;
  /** A made code keeps who it was made for when it is a batch, and its start. */
  made: { batch: boolean } | null;
  /** Today's lowest price of each product seen on the board, by product id. */
  prices: Record<string, number>;
  fields: Record<string, string>;
  locked: boolean;
  pending: boolean;
  /** The saving last set, offered to every chosen product at once. */
  last: Saving;
  onWho: (w: Who) => void;
  onPerson: (p: CodePerson) => void;
  onSet: (patch: Partial<Draft>) => void;
  onSameForAll: () => void;
  onSubmit: () => void;
  /** Brings a product on the code into view on the board, so one from an earlier search can still be changed. */
  onFind: (t: CodeTarget) => void;
  /** Takes a product off the code from the panel, such as one gone from Products that the board no longer shows. */
  onRemove: (t: CodeTarget) => void;
};

/**
 * The code itself, beside the board (owner, 9 Dec 2026): who it is for, what shoppers type, when it ends, and each
 * chosen product with its saving and new price, with what one of each saves in all. Make code saves it, live.
 */
export function BoardSummary({ draft, who, made, prices, fields, locked, pending, last, onWho, onPerson, onSet, onSameForAll, onSubmit, onFind, onRemove }: Props) {
  const batch = who === "batch";
  // Only a total that counts every product: one found in an earlier search may have no price here yet.
  const priced = draft.targets.every((t) => t.product_id in prices);
  const saved = draft.targets.reduce((sum, t) => {
    const p = prices[t.product_id] ?? 0;
    return sum + (p > 0 ? p - priceWithSaving(t, p) : 0);
  }, 0);
  // One shopper is a choice to finish: without them the code would work for anyone.
  const needPerson = who === "one" && !draft.for_person;
  const allSame = draft.targets.every((t) => t.kind === last.kind && t.value === last.value);
  return (
    <section aria-labelledby="board-code" className="grid gap-5 border border-border bg-surface p-4 sm:p-5">
      <div className="grid gap-1">
        <h2 id="board-code" className="font-display text-xl">
          Your code
        </h2>
        <p className="text-sm text-muted-foreground">Live as soon as it is made, and stops the moment it is switched off.</p>
      </div>
      <fieldset disabled={locked} className="grid gap-5">
        {made?.batch ? (
          <p className="text-sm text-foreground">A batch of codes, one for each person.</p>
        ) : (
          <div className="grid gap-2">
            <ChoiceToggle label="Who is it for?" options={made ? WHOS.filter((w) => w.value !== "batch") : WHOS} value={who} disabled={locked} onChange={onWho} className="grid-cols-1" />
            {who === "new" || who === "anyone" ? <OfferedSwitch on={draft.offered} disabled={locked} onChange={(v) => onSet({ offered: v })} /> : null}
            {who === "one" ? <ShopperChoices first="" chosen={draft.for_person} onPick={onPerson} /> : null}
            {fields.for_customer_id ? <p role="alert" className="text-xs text-danger">{fields.for_customer_id}</p> : null}
            {batch && !made ? (
              <FormField id="board-count" label="How many codes" error={fields.batch_size} hint="Up to 500. Each code works once.">
                <Input {...fieldProps("board-count", fields.batch_size, true)} inputMode="numeric" value={shown(draft.batch_size ?? 0)} onChange={(e) => onSet({ batch_size: whole(e.target.value, MAX.batch) })} className="h-11 w-32 sm:h-9" />
              </FormField>
            ) : null}
          </div>
        )}
        <FormField
          id="board-code-text"
          label={batch ? "Codes start with" : "Code"}
          error={fields.code}
          hint={batch ? `Each code is this, a dash and 8 letters and numbers, like ${draft.code || "DIWALI"}-7KQ3MZP2.` : "What shoppers type, like WELCOME10. Letters, numbers and dashes."}
        >
          <Input {...fieldProps("board-code-text", fields.code, true)} value={draft.code} autoComplete="off" spellCheck={false} maxLength={batch ? 15 : 24} readOnly={made?.batch}
            onChange={(e) => onSet({ code: codeText(e.target.value) })} className="h-11 font-mono tracking-wide sm:h-9" />
        </FormField>

        <div className="grid gap-2">
          <div className="flex items-baseline justify-between gap-3">
            <h3 className="text-xs tracking-[0.18em] text-muted-foreground uppercase">On the code</h3>
            {draft.targets.length > 1 && !allSame ? (
              <Button type="button" variant="ghost" className="h-11 gap-1.5 px-2 text-xs sm:h-8" onClick={onSameForAll}>
                <Copy aria-hidden strokeWidth={1.5} className="size-3.5" />
                {`${savingWords(last).replace(" each piece", "")} on all`}
              </Button>
            ) : null}
          </div>
          {fields.targets ? <p role="alert" className="text-xs text-danger">{fields.targets}</p> : null}
          {draft.targets.length === 0 ? (
            <p className="text-sm text-muted-foreground">Tap a product to give it its own saving.</p>
          ) : (
            <SavingsList
              targets={draft.targets}
              label="Products on the code"
              onFind={onFind}
              onRemove={onRemove}
              errors={fields}
              end={(t) => {
                const p = prices[t.product_id] ?? 0;
                return p > 0 ? (
                  <span className="shrink-0 text-right text-xs tabular-nums">
                    <s className="mr-1.5 text-muted-foreground">{formatPaise(p)}</s>
                    <span className="text-foreground">{formatPaise(priceWithSaving(t, p))}</span>
                  </span>
                ) : null;
              }}
            />
          )}
          {priced && saved > 0 ? (
            <p className="flex items-baseline justify-between gap-3 pt-1 text-sm">
              <span className="text-muted-foreground">One of each saves</span>
              <span className="font-display text-2xl text-foreground">
                ₹<RollingNumber value={Math.round(saved / 100)} />
              </span>
            </p>
          ) : null}
        </div>

        <div className="grid gap-4">
          <WhenField label="Ends" value={draft.ends_at} onChange={(v) => onSet({ ends_at: v })} error={fields.ends_at} disabled={locked} />
          {batch || who === "new" ? null : (
            <FormField id="board-each" label="Uses for each person" error={fields.max_per_person}>
              <Input {...fieldProps("board-each", fields.max_per_person)} inputMode="numeric" value={shown(draft.max_per_person)} onChange={(e) => onSet({ max_per_person: whole(e.target.value, MAX.each) })} className="h-11 w-24 sm:h-9" />
            </FormField>
          )}
          {who === "one" || batch ? (
            <label className="flex min-h-11 items-center justify-between gap-3 text-sm">
              First order only
              <Switch checked={draft.first_order_only} disabled={locked} onCheckedChange={(v) => onSet({ first_order_only: v })} />
            </label>
          ) : null}
        </div>
      </fieldset>
      {needPerson && !locked ? <p className="-mt-2 text-xs text-muted-foreground">Choose the shopper first.</p> : null}
      {locked && !pending ? null : (
        <Button type="button" className="h-11 w-full gap-2" disabled={pending || needPerson} onClick={onSubmit}>
          <Check aria-hidden strokeWidth={1.75} />
          {pending ? "Saving" : made ? "Save code" : batch ? "Make codes" : "Make code"}
        </Button>
      )}
    </section>
  );
}
