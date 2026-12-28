"use client";

import { Plus, X } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { duration, ease, easeInOut } from "@/lib/motion";

export type Question = { question: string; answer: string };

/** The most questions one list takes, as the server keeps it (backend internal/catalog/story.go). */
export const MAX_QUESTIONS = 8;

type Props = {
  value: Question[];
  /** The server's name for the list ("questions", "contact.questions"), which its refusals start with. */
  field: string;
  errors: Record<string, string>;
  onChange: (next: Question[]) => void;
  /** Said once the list is full. */
  full: string;
  /** What an empty first question suggests. */
  hint?: { question: string; answer: string };
};

/** Questions with their answers, one under another: a product's own, and the ones on the contact page. */
export function QuestionsField({ value, field, errors, onChange, full, hint = { question: "Does it run true to size?", answer: "Yes. Order your usual size; the felt softens a little with wear." } }: Props) {
  const reduce = useReducedMotion();
  // A question has no id of its own, so each row keeps one here: the row taken out is the one that folds away.
  const [keys, setKeys] = useState(() => value.map((_, i) => i));
  if (keys.length !== value.length) setKeys(value.map((_, i) => i));
  const gone = reduce ? { opacity: 0 } : { opacity: 0, height: 0 };
  return (
    <>
      {errors[field] ? <p className="text-sm text-danger">{errors[field]}</p> : null}
      <ul className="grid">
        <AnimatePresence initial={false}>
          {value.map((q, i) => (
            <motion.li
              key={keys[i]}
              initial={gone}
              animate={{ opacity: 1, height: "auto", transition: { duration: duration.fast, ease } }}
              exit={{ ...gone, transition: { duration: duration.fast, ease: easeInOut } }}
              className="overflow-hidden"
            >
              <QuestionRow
                index={i}
                question={q}
                hint={hint}
                errors={[errors[`${field}.${i}.question`], errors[`${field}.${i}.answer`]]}
                onChange={(next) => onChange(value.map((x, j) => (j === i ? next : x)))}
                onRemove={() => {
                  setKeys(keys.filter((_, j) => j !== i));
                  onChange(value.filter((_, j) => j !== i));
                }}
              />
            </motion.li>
          ))}
        </AnimatePresence>
      </ul>
      {value.length < MAX_QUESTIONS ? (
        <Button
          type="button"
          variant="outline"
          className="h-11 w-fit sm:h-9"
          onClick={() => {
            setKeys([...keys, Math.max(-1, ...keys) + 1]);
            onChange([...value, { question: "", answer: "" }]);
          }}
        >
          <Plus aria-hidden strokeWidth={1.5} />
          Add a question
        </Button>
      ) : (
        <p className="text-sm text-muted-foreground">{full}</p>
      )}
    </>
  );
}

type RowProps = { index: number; question: Question; hint: Question; errors: [string?, string?]; onChange: (next: Question) => void; onRemove: () => void };

function QuestionRow({ index, question, hint, errors: [qErr, aErr], onChange, onRemove }: RowProps) {
  const id = useId();
  return (
    <div className="mb-4 grid gap-2 border-l border-border pl-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-start">
      <div className="grid gap-2">
        <label htmlFor={`${id}-q`} className="sr-only">{`Question ${index + 1}`}</label>
        <Input id={`${id}-q`} value={question.question} placeholder={hint.question} maxLength={160} aria-invalid={!!qErr} onChange={(e) => onChange({ ...question, question: e.target.value })} className="h-11 text-base sm:h-9 sm:text-sm" />
        {qErr ? <p role="alert" className="text-xs text-danger">{qErr}</p> : null}
        <label htmlFor={`${id}-a`} className="sr-only">{`Answer ${index + 1}`}</label>
        <Textarea id={`${id}-a`} value={question.answer} rows={3} placeholder={hint.answer} maxLength={800} aria-invalid={!!aErr} onChange={(e) => onChange({ ...question, answer: e.target.value })} className="min-h-20 text-base sm:text-sm" />
        {aErr ? <p role="alert" className="text-xs text-danger">{aErr}</p> : null}
      </div>
      <RemoveButton label={`Remove question ${index + 1}`} onClick={onRemove} />
    </div>
  );
}

/** The small cross beside a row that takes it out. */
export function RemoveButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button type="button" aria-label={label} onClick={onClick} className="inline-flex size-11 items-center justify-center text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 sm:size-9">
      <X aria-hidden className="size-4" strokeWidth={1.5} />
    </button>
  );
}
