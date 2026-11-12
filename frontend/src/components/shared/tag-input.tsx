"use client";

import { X } from "lucide-react";
import { useId, useState } from "react";

import { addTags, tagProblem, type TagRules } from "@/lib/tags";
import { cn } from "@/lib/utils";

type TagInputProps = {
  id?: string;
  values: readonly string[];
  onChange: (values: string[]) => void;
  rules: TagRules;
  placeholder?: string;
  disabled?: boolean;
  /** Names what the tags are, for the remove buttons ("size", "colour"). */
  noun: string;
};

/**
 * Words as tags. Enter or a comma adds, a paste of "S, M, L" adds three, Backspace on an
 * empty box takes the last one off. Repeats and words that are too long are refused with a note.
 */
export function TagInput({ id, values, onChange, rules, placeholder, disabled, noun }: TagInputProps) {
  const own = useId();
  const inputId = id ?? own;
  const [text, setText] = useState("");
  const [problem, setProblem] = useState<string | null>(null);

  const commit = (raw: string) => {
    if (!raw.trim()) return;
    const result = addTags(values, raw, rules);
    setProblem(tagProblem(result, rules));
    if (result.values.length !== values.length) onChange(result.values);
    setText("");
  };

  return (
    <div className="flex flex-col gap-1">
      <div className={cn("flex min-h-11 flex-wrap items-center gap-1.5 rounded-lg border border-input px-2 py-1.5 focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50 sm:min-h-9", disabled && "opacity-50")}>
        {values.map((v) => (
          <span key={v} className="inline-flex h-8 items-center gap-0.5 bg-surface-strong pl-2.5 text-sm text-foreground">
            {v}
            <button
              type="button"
              disabled={disabled}
              aria-label={`Remove ${noun} ${v}`}
              onClick={() => onChange(values.filter((x) => x !== v))}
              className="flex size-8 items-center justify-center text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground"
            >
              <X aria-hidden strokeWidth={1.5} className="size-3.5" />
            </button>
          </span>
        ))}
        <input
          id={inputId}
          value={text}
          disabled={disabled}
          placeholder={values.length === 0 ? placeholder : undefined}
          autoComplete="off"
          aria-describedby={problem ? `${inputId}-problem` : undefined}
          onChange={(e) => {
            const v = e.target.value;
            if (/[,\n]/.test(v)) commit(v);
            else {
              setText(v);
              if (problem) setProblem(null);
            }
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              commit(text);
            } else if (e.key === "Backspace" && text === "" && values.length > 0) {
              onChange(values.slice(0, -1));
            }
          }}
          onBlur={() => commit(text)}
          className="h-8 min-w-24 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground sm:text-sm"
        />
      </div>
      <p id={`${inputId}-problem`} role={problem ? "alert" : undefined} className="min-h-4 text-xs text-danger">
        {problem}
      </p>
    </div>
  );
}
