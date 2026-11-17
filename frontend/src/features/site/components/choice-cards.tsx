"use client";

import { useId } from "react";

/** One choice of a fixed set: the key the server keeps, the name people read and an optional line under it. */
export type ChoiceOption = { key: string; name: string; note?: string };

type Props<T extends ChoiceOption> = {
  legend: string;
  hint: string;
  options: T[];
  value: string;
  error?: string;
  disabled: boolean;
  sample: (o: T) => React.ReactNode;
  onPick: (key: string) => void;
};

/** A row of radio cards, each showing its choice drawn for real (a font, a set of greys), so the pick is made by eye. */
export function ChoiceCards<T extends ChoiceOption>({ legend, hint, options, value, error, disabled, sample, onPick }: Props<T>) {
  const name = useId();
  const hintId = `${name}-hint`;
  const errorId = `${name}-error`;
  return (
    <fieldset aria-describedby={error ? `${hintId} ${errorId}` : hintId} className="@container grid gap-3">
      {/* A legend sits outside the grid, so the hint gets its own top space instead of a negative margin. */}
      <legend className="mb-2 text-sm font-medium text-foreground">{legend}</legend>
      <p id={hintId} className="text-xs text-pretty text-muted-foreground">{hint}</p>
      <div className="grid gap-2 @md:grid-cols-2">
        {options.map((o) => (
          <label
            key={o.key}
            className="group grid cursor-pointer content-start gap-2 border border-border p-3 transition-colors hover:border-border-strong has-[input:checked]:border-foreground has-[input:disabled]:cursor-not-allowed has-[input:disabled]:opacity-60 has-[input:focus-visible]:ring-2 has-[input:focus-visible]:ring-ring"
          >
            <input type="radio" name={name} value={o.key} checked={value === o.key} disabled={disabled} onChange={() => onPick(o.key)} className="sr-only" />
            <span className="flex items-center justify-between gap-3 text-sm text-foreground">
              {o.name}
              <span aria-hidden className="grid size-4 shrink-0 place-items-center rounded-full border border-border-strong group-has-[input:checked]:border-foreground">
                <span className="size-2 rounded-full bg-foreground opacity-0 group-has-[input:checked]:opacity-100" />
              </span>
            </span>
            {sample(o)}
            {o.note ? <span className="text-xs text-pretty text-muted-foreground">{o.note}</span> : null}
          </label>
        ))}
      </div>
      {error ? <p id={errorId} className="text-sm text-danger">{error}</p> : null}
    </fieldset>
  );
}
