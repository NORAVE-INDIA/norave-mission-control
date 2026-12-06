"use client";

import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";

import { type AiWords, AiWordsMenu } from "./ai-words";

/** A field's default words and how to put them back (Phase D). The button shows only when the box differs. */
export type Restore = {
  /** The default, from the server. */
  value: string;
  /** What the box holds now. */
  current: string;
  onRestore: (value: string) => void;
  disabled?: boolean;
  /** An empty box already shows the default (the store's own words), so it needs no Restore. */
  blankIsDefault?: boolean;
  /** The field holds an amount, not words, so the question says so. */
  amount?: boolean;
};

/** True when the box already holds the default (spaces at the ends do not count), or is empty where empty means it. */
export function isDefault(r: Restore): boolean {
  const now = r.current.trim();
  return now === r.value.trim() || (!!r.blankIsDefault && now === "");
}

/**
 * Restore default (Phase D, rule 4): a quiet button by a field's label that asks first, showing the default words in
 * full, then fills the box and puts the cursor in it. It never saves: the form's own Save does. The button hides once
 * the box holds the default; the dialog stays mounted so it closes softly.
 */
export function RestoreDefault({ label, restore, fieldId }: { label: string; restore: Restore; fieldId?: string }) {
  const [asking, setAsking] = useState(false);
  const shown = !isDefault(restore);
  return (
    <>
      {shown ? (
        <Button
          type="button"
          variant="ghost"
          aria-label={`Restore the default ${label}`}
          className="-my-2 h-11 px-2 text-xs text-muted-foreground hover:text-foreground sm:-my-1 sm:h-7"
          disabled={restore.disabled}
          onClick={() => setAsking(true)}
        >
          Restore default
        </Button>
      ) : null}
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title="Put the default back?"
        description={`The ${restore.amount ? "amount" : "words"} in ${label} ${restore.amount ? "is" : "are"} replaced by the default below. Nothing changes until you save.`}
        confirmLabel="Restore default"
        onConfirm={() => {
          restore.onRestore(restore.value);
          setAsking(false);
          // The button is gone now: the cursor goes to the box that changed.
          if (fieldId) requestAnimationFrame(() => document.getElementById(fieldId)?.focus());
        }}
      >
        <blockquote className="max-h-60 overflow-y-auto border-l border-border pl-3 text-sm whitespace-pre-wrap text-foreground">{restore.value}</blockquote>
      </ConfirmDialog>
    </>
  );
}

/** A field's label, with AI help and Restore default at its right when the field has them. */
export function LabelRow({ htmlFor, label, restore, ai, className }: { htmlFor: string; label: string; restore?: Restore; ai?: AiWords; className?: string }) {
  if (!restore && !ai) {
    return (
      <Label htmlFor={htmlFor} className={className}>
        {label}
      </Label>
    );
  }
  return (
    <div className="flex min-h-5 flex-wrap items-center gap-x-1 gap-y-1">
      <Label htmlFor={htmlFor} className={cn("mr-auto", className)}>
        {label}
      </Label>
      {ai ? <AiWordsMenu label={label} ai={ai} /> : null}
      {restore ? <RestoreDefault label={label} restore={restore} fieldId={htmlFor} /> : null}
    </div>
  );
}

/**
 * Restore for each field of a card whose words have defaults: `r("text")` is that field's Restore, or undefined when
 * the card has no default for it or the person cannot change it. `set` puts one field's new words in the card.
 */
export function restoreFor<T extends object>(
  defaults: Partial<Record<keyof T & string, string>> | undefined,
  values: T,
  set: (k: keyof T & string, value: string) => void,
  { canRestore, disabled, blankIsDefault = false }: { canRestore: boolean; disabled: boolean; blankIsDefault?: boolean },
) {
  return (k: keyof T & string): Restore | undefined => {
    const value = defaults?.[k];
    const current = values[k];
    if (!canRestore || !value || typeof current !== "string") return undefined;
    return { value, current, onRestore: (v) => set(k, v), disabled, blankIsDefault };
  };
}
