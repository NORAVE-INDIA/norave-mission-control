"use client";

import { Check, PenLine, type LucideIcon } from "lucide-react";
import { forwardRef } from "react";

import { cn } from "@/lib/utils";

/** Every answer has an icon (owner rule, 5 Dec 2026: every choice carries an icon) and may say in a line what it does. */
export type Answer<T extends string> = { value: T; label: string; hint?: string; icon: LucideIcon };

/** Arrow keys walk between the answers of one question; Space or Enter picks. */
function walk(e: React.KeyboardEvent<HTMLButtonElement>) {
  if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
  const rows = [...(e.currentTarget.closest("[data-answers]")?.querySelectorAll<HTMLElement>("[data-answer]") ?? [])];
  const i = rows.indexOf(e.currentTarget);
  e.preventDefault();
  rows[(i + (e.key === "ArrowDown" ? 1 : -1) + rows.length) % rows.length]?.focus();
}

type AnswerRowProps = {
  answer: Answer<string>;
  on: boolean;
  multi: boolean;
  onPick: () => void;
  /** Set when the row opens its choices under it instead of being a tick: a plain button that says it is open. */
  expanded?: boolean;
  /** The id of what it opens. */
  controls?: string;
  id?: string;
};

/** One answer: its icon, its words and what it does, and a round mark (or a tick box when several may be picked). */
export function AnswerRow({ answer, on, multi, onPick, expanded, controls, id }: AnswerRowProps) {
  const Icon = answer.icon;
  const opens = expanded !== undefined;
  return (
    <button
      type="button"
      id={id}
      role={opens ? undefined : multi ? "checkbox" : "radio"}
      aria-checked={opens ? undefined : on}
      aria-expanded={expanded}
      aria-controls={controls}
      data-answer
      onClick={onPick}
      onKeyDown={walk}
      className={cn(
        "flex min-h-14 w-full items-center gap-3 border px-3 py-2.5 text-left outline-none transition-[border-color,background-color,transform] duration-150 ease-out active:scale-[0.99] focus-visible:ring-2 focus-visible:ring-ring",
        on ? "border-foreground bg-surface" : "border-border hover:bg-surface",
      )}
    >
      <span aria-hidden className={cn("grid size-9 shrink-0 place-items-center border transition-colors duration-150", on ? "border-foreground bg-foreground text-background" : "border-border text-muted-foreground")}>
        <Icon strokeWidth={1.5} className="size-4" />
      </span>
      <span className="grid min-w-0 flex-1 gap-0.5">
        <span className="text-sm text-foreground">{answer.label}</span>
        {answer.hint ? <span className="text-xs leading-snug text-muted-foreground">{answer.hint}</span> : null}
      </span>
      <span aria-hidden className={cn("grid size-5 shrink-0 place-items-center border transition-colors duration-150", multi ? "" : "rounded-full", on ? "border-foreground bg-foreground text-background" : "border-border")}>
        {on ? multi ? <Check strokeWidth={2.5} className="size-3" /> : <span className="size-1.5 rounded-full bg-background" /> : null}
      </span>
    </button>
  );
}

type AnswersProps<T extends string> = {
  /** The question, read out by screen readers. */
  label: string;
  answers: readonly Answer<T>[];
  picked: readonly T[];
  onPick: (value: T) => void;
  /** Several may be picked (tick boxes) instead of one. */
  multi?: boolean;
};

/** The answers to one question, one under another, as on the Approval Card the owner chose (9 Dec 2026). */
export function Answers<T extends string>({ label, answers, picked, onPick, multi = false }: AnswersProps<T>) {
  return (
    <div role={multi ? "group" : "radiogroup"} aria-label={label} data-answers className="grid gap-2">
      {answers.map((a) => (
        <AnswerRow key={a.value} answer={a} on={picked.includes(a.value)} multi={multi} onPick={() => onPick(a.value)} />
      ))}
    </div>
  );
}

type OwnAnswerProps = Omit<React.ComponentProps<"input">, "className" | "prefix"> & {
  /** In use: drawn like a picked answer. */
  on?: boolean;
  invalid?: boolean;
  /** A sign before or after the typing, such as ₹ or %. */
  before?: string;
  after?: string;
};

/** "Type your own": an answer the person writes, under the quick picks. */
export const OwnAnswer = forwardRef<HTMLInputElement, OwnAnswerProps>(function OwnAnswer({ on = false, invalid = false, before, after, ...input }, ref) {
  return (
    <label
      className={cn(
        "flex min-h-14 items-center gap-3 border px-3 transition-colors duration-150 focus-within:border-foreground",
        invalid ? "border-danger" : on ? "border-foreground bg-surface" : "border-dashed border-border hover:bg-surface",
      )}
    >
      <span aria-hidden className="grid size-9 shrink-0 place-items-center border border-border text-muted-foreground">
        <PenLine strokeWidth={1.5} className="size-4" />
      </span>
      {before ? <span aria-hidden className="text-sm text-muted-foreground">{before}</span> : null}
      <input ref={ref} aria-invalid={invalid || undefined} className="h-11 min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground" {...input} />
      {after ? <span aria-hidden className="text-sm text-muted-foreground">{after}</span> : null}
    </label>
  );
});

type NumberQuestionProps = {
  label: string;
  picks: readonly number[];
  icon: LucideIcon;
  word: (n: number) => string;
  hint?: (n: number) => string;
  value: number | null;
  own: string;
  /** The highest number taken; typing past it stays at it. */
  max: number;
  onPick: (n: number) => void;
  onOwn: (n: number) => void;
  /** Enter in "Type your own", in place of sending the form round it. */
  onEnter?: () => void;
  before?: string;
  after?: string;
  error?: string;
};

/** Quick picks for a number, and "Type your own" under them. A cleared box gives 0. */
export function NumberQuestion({ label, picks, icon, word, hint, value, own, max, onPick, onOwn, onEnter, before, after, error }: NumberQuestionProps) {
  const answers = picks.map((n) => ({ value: String(n), label: word(n), hint: hint?.(n), icon }));
  return (
    <div className="grid gap-2">
      <Answers label={label} answers={answers} picked={own === "" && value !== null ? [String(value)] : []} onPick={(v) => onPick(Number(v))} />
      <OwnAnswer
        aria-label={`${label}, your own`}
        placeholder="Type your own"
        inputMode="numeric"
        value={own}
        on={own !== ""}
        invalid={Boolean(error)}
        before={before}
        after={after}
        onChange={(e) => onOwn(Math.min(Number(e.target.value.replace(/\D/g, "")) || 0, max))}
        onKeyDown={(e) => {
          if (onEnter && e.key === "Enter") {
            e.preventDefault();
            onEnter();
          }
        }}
      />
      {error ? <p role="alert" className="text-xs text-danger">{error}</p> : null}
    </div>
  );
}

type StepDotsProps = {
  count: number;
  at: number;
  /** The furthest question reached: dots up to it can be tapped. */
  reached: number;
  onGo: (i: number) => void;
};

/** Where the person is: a ring for this question, filled dots for the ones reached, open ones ahead. */
export function StepDots({ count, at, reached, onGo }: StepDotsProps) {
  return (
    <div className="flex flex-wrap items-center" role="group" aria-label="Questions">
      {Array.from({ length: count }, (_, i) => (
        <button
          key={i}
          type="button"
          aria-label={`Question ${i + 1} of ${count}`}
          aria-current={i === at ? "step" : undefined}
          disabled={i > reached}
          onClick={() => onGo(i)}
          className="grid size-7 place-items-center outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-default"
        >
          <span
            aria-hidden
            className={cn(
              "rounded-full transition-[width,height,background-color,border-color] duration-200 ease-out",
              i === at ? "size-2.5 border-2 border-foreground" : i <= reached ? "size-1.5 bg-muted-foreground" : "size-1.5 border border-muted-foreground",
            )}
          />
        </button>
      ))}
    </div>
  );
}
