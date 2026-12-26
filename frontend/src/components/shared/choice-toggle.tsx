"use client";

import type { LucideIcon } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { useId } from "react";

import { cn } from "@/lib/utils";

/** Every choice has an icon (owner rule, 5 Dec 2026: every button carries an icon); the type refuses one without. */
export type ChoiceOption<T extends string> = { value: T; label: string; description?: string; disabled?: boolean; icon: LucideIcon };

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
  /** The id of the note or error under it, read out with the choice. */
  describedBy?: string;
};

/**
 * A switch between a few choices: one is always on, and picking another switches straight away. Arrow keys move
 * between the choices that can be picked. Two columns by default; pass grid classes for more. Used for the home
 * page rail, a piece's pictures or 3D model, and the payments switch.
 */
export function ChoiceToggle<T extends string>({ label, options, value, onChange, disabled = false, className, itemClassName, describedBy }: Props<T>) {
  const usable = options.filter((o) => !o.disabled);
  const id = useId();
  const reduce = useReducedMotion();
  const move = (step: number, row: HTMLElement | null) => {
    const i = usable.findIndex((o) => o.value === value);
    const next = usable[(i + step + usable.length) % usable.length];
    if (!next || next.value === value) return;
    onChange(next.value);
    // The keyboard goes with the choice, so the focus ring is never left on the one just left.
    row?.querySelectorAll("button")[options.indexOf(next)]?.focus();
  };
  return (
    <div role="radiogroup" aria-label={label} aria-describedby={describedBy} className={cn("grid grid-cols-2 gap-1 border border-border bg-surface p-1", className)}>
      {options.map((o) => {
        const on = value === o.value;
        const Icon = o.icon;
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
                move(e.key === "ArrowRight" ? 1 : -1, e.currentTarget.parentElement);
              }
            }}
            className={cn(
              "relative flex min-h-11 flex-col items-start gap-0.5 px-4 py-2 text-left transition-[background-color,color,transform] duration-150 ease-out active:scale-[0.98] disabled:cursor-not-allowed",
              on ? "text-background" : "text-foreground enabled:hover:bg-background disabled:text-muted-foreground",
              !o.description && "justify-center",
              itemClassName,
            )}
          >
            {/* The black block slides to the picked choice, so the switch is seen to move. */}
            {on ? <motion.span layoutId={`${id}-on`} aria-hidden className="absolute inset-0 bg-foreground" transition={reduce ? { duration: 0 } : { type: "spring", duration: 0.28, bounce: 0 }} /> : null}
            <span className="relative flex items-center gap-2 text-sm font-medium">
              {Icon ? <Icon aria-hidden className="size-4 shrink-0" strokeWidth={1.5} /> : null}
              {o.label}
            </span>
            {o.description ? <span className={cn("relative text-xs text-pretty", on ? "text-background/75" : "text-muted-foreground")}>{o.description}</span> : null}
          </button>
        );
      })}
    </div>
  );
}
