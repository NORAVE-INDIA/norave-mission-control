"use client";

import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";

/** A field's default words and how to put them back (Phase D). The button shows only when the box differs. */
export type Restore = {
  /** The default, from the server. */
  value: string;
  /** What the box holds now. */
  current: string;
  onRestore: (value: string) => void;
  disabled?: boolean;
};

/** True when the box already holds the default (spaces at the ends do not count). */
export function isDefault(r: Restore): boolean {
  return r.current.trim() === r.value.trim();
}

/**
 * Restore default (Phase D, rule 4): a quiet button by a field's label that asks first, showing the default words in
 * full, then fills the box. It never saves: the form's own Save does. Hidden when the box already holds the default.
 */
export function RestoreDefault({ label, restore }: { label: string; restore: Restore }) {
  const [asking, setAsking] = useState(false);
  if (isDefault(restore)) return null;
  return (
    <>
      <Button
        type="button"
        variant="ghost"
        aria-label={`Restore the default ${label.toLowerCase()}`}
        className="-my-2 h-11 px-2 text-xs text-muted-foreground hover:text-foreground sm:-my-1 sm:h-7"
        disabled={restore.disabled}
        onClick={() => setAsking(true)}
      >
        Restore default
      </Button>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title="Put the default back?"
        description={`The words in ${label} are replaced by the default below. Nothing changes until you save.`}
        confirmLabel="Restore default"
        onConfirm={() => {
          restore.onRestore(restore.value);
          setAsking(false);
        }}
      >
        <blockquote className="max-h-60 overflow-y-auto border-l border-border pl-3 text-sm whitespace-pre-wrap text-foreground">{restore.value}</blockquote>
      </ConfirmDialog>
    </>
  );
}

/** A field's label, with Restore default at its right when the field has a default. */
export function LabelRow({ htmlFor, label, restore, className }: { htmlFor: string; label: string; restore?: Restore; className?: string }) {
  if (!restore) {
    return (
      <Label htmlFor={htmlFor} className={className}>
        {label}
      </Label>
    );
  }
  return (
    <div className="flex min-h-5 items-center justify-between gap-2">
      <Label htmlFor={htmlFor} className={className}>
        {label}
      </Label>
      <RestoreDefault label={label} restore={restore} />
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
  { canRestore, disabled }: { canRestore: boolean; disabled: boolean },
) {
  return (k: keyof T & string): Restore | undefined => {
    const value = defaults?.[k];
    const current = values[k];
    if (!canRestore || !value || typeof current !== "string") return undefined;
    return { value, current, onRestore: (v) => set(k, v), disabled };
  };
}
