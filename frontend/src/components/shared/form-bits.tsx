"use client";

import type { LucideIcon } from "lucide-react";

import { Input } from "@/components/ui/input";
import type { AiWords } from "@/components/shared/ai-words";
import { LabelRow, type Restore } from "@/components/shared/restore-default";
import { TitleIcon } from "@/components/shared/title-icon";
import { cn } from "@/lib/utils";

/** The pieces long forms share (seller details, invoices, delivery): a labelled text box and a bordered section. */

export const BUTTON = "h-11 px-4 sm:h-9";

type FieldProps = {
  id: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  error?: string;
  hint?: string;
  max: number;
  inputMode?: "text" | "numeric" | "email" | "tel";
  upper?: boolean;
  disabled?: boolean;
  placeholder?: string;
  autoComplete?: string;
  className?: string;
  /** The field's default and how to put it back: shows Restore default by the label (Phase D). */
  restore?: Restore;
  /** AI help with the field's words (Phase D, De). */
  ai?: AiWords;
};

/** One labelled text box with its hint or error underneath. */
export function Field({ id, label, value, onChange, error, hint, max, inputMode, upper, disabled, placeholder, autoComplete, className, restore, ai }: FieldProps) {
  return (
    <div className={cn("grid min-w-0 content-start gap-1.5", className)}>
      <LabelRow htmlFor={id} label={label} restore={restore} ai={ai} />
      <Input
        id={id}
        value={value}
        maxLength={max}
        inputMode={inputMode}
        disabled={disabled}
        placeholder={placeholder}
        autoComplete={autoComplete}
        aria-invalid={!!error}
        aria-describedby={`${id}-note`}
        onChange={(e) => onChange(upper ? e.target.value.toUpperCase() : e.target.value)}
        className="h-11 sm:h-9"
      />
      <p id={`${id}-note`} className={cn("text-xs", error ? "text-danger" : "text-muted-foreground")}>
        {error || hint || "\u00a0"}
      </p>
    </div>
  );
}

/** A bordered part of a long form, with a display heading and a quiet line under it. */
export function Section({ title, icon: Icon, text, action, children }: { title: string; icon?: LucideIcon; text?: string; action?: React.ReactNode; children: React.ReactNode }) {
  return (
    <section className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-4 border border-border p-4 sm:p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <h2 className="flex items-center gap-2 font-display text-lg text-foreground">
            {Icon ? <TitleIcon icon={Icon} /> : null}
            {title}
          </h2>
          {text ? <p className="text-xs text-muted-foreground">{text}</p> : null}
        </div>
        {action}
      </div>
      {children}
    </section>
  );
}
