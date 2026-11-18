"use client";

import { cn } from "@/lib/utils";

export type ChoiceOption<T extends string> = { value: T; label: string; description?: string; disabled?: boolean };

type Props<T extends string> = {
  /** What is being chosen, read out by screen readers. */
  label: string;
  options: readonly ChoiceOption<T>[];
  value: T;
  onChange: (next: T) => void;
  disabled?: boolean;
  className?: string;
  /** Extra classes for each choice, such as a minimum width. */
  itemClassName?: string;
};

/**
 * A switch between a few choices: one is always on, and picking another switches straight away. Arrow keys move
 * between the choices that can be picked. Two columns by default; pass grid classes for more. Used for the home
 * page rail, a piece's pictures or 3D model, and the payments switch.
 */
export function ChoiceToggle<T extends string>({ label, options, value, onChange, disabled = false, className, itemClassName }: Props<T>) {
  const usable = options.filter((o) => !o.disabled);
  const move = (step: number) => {
    const i = usable.findIndex((o) => o.value === value);
    const next = usable[(i + step + usable.length) % usable.length];
    if (next && next.value !== value) onChange(next.value);
  };
  return (
    <div role="radiogroup" aria-label={label} className={cn("grid grid-cols-2 gap-1 border border-border bg-surface p-1", className)}>
      {options.map((o) => {
        const on = value === o.value;
        return (
          <button
            key={o.value}
            type="button"
            role="radio"
            aria-checked={on}
            disabled={disabled || o.disabled}
            onClick={() => !on && onChange(o.value)}
            onKeyDown={(e) => {
              if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
                e.preventDefault();
                move(e.key === "ArrowRight" ? 1 : -1);
              }
            }}
            className={cn(
              "flex min-h-11 flex-col items-start gap-0.5 px-4 py-2 text-left transition-[background-color,color,transform] duration-150 ease-out active:scale-[0.98] disabled:cursor-not-allowed",
              on ? "bg-foreground text-background" : "text-foreground enabled:hover:bg-background disabled:text-muted-foreground",
              itemClassName,
            )}
          >
            <span className="text-sm font-medium">{o.label}</span>
            {o.description ? <span className={cn("text-xs text-pretty", on ? "text-background/75" : "text-muted-foreground")}>{o.description}</span> : null}
          </button>
        );
      })}
    </div>
  );
}
