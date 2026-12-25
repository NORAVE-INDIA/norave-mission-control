"use client";

import { Plus, X } from "lucide-react";
import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useUpdateProduct } from "../api/hooks";
import type { Product } from "../api/schemas";
import { EditorSection } from "./editor-section";

type Detail = Product["details"][number];
type Question = Product["questions"][number];

/** Limits the server keeps. */
const MAX_DETAILS = 12;
const MAX_QUESTIONS = 8;

const INPUT = "h-11 text-base sm:h-9 sm:text-sm";
const LABEL = "text-[0.6875rem] tracking-[0.18em] text-muted-foreground uppercase";

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/**
 * The product's facts (Material: Full grain leather) and the questions shoppers ask, with answers. The store shows
 * them on the product page, and search engines and AI assistants read them. Saved on their own, like the photos.
 */
export function StorySection({ product, disabled }: { product: Product; disabled: boolean }) {
  const update = useUpdateProduct(product.id);
  // The lists start from the saved product; after a save the server's answer becomes the new start.
  const [base, setBase] = useState({ details: product.details, questions: product.questions });
  const [details, setDetails] = useState<Detail[]>(product.details);
  const [questions, setQuestions] = useState<Question[]>(product.questions);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [said, setSaid] = useState("");
  const dirty = !same(details, base.details) || !same(questions, base.questions);
  // Someone else saved this product: take their lists when nothing here is unsaved.
  if (!dirty && (!same(product.details, base.details) || !same(product.questions, base.questions))) {
    setBase({ details: product.details, questions: product.questions });
    setDetails(product.details);
    setQuestions(product.questions);
  }
  const off = disabled || update.isPending;

  const save = () => {
    setErrors({});
    setSaid("");
    update.mutate(
      { version: product.version, details, questions },
      {
        onSuccess: (p) => {
          setBase({ details: p.details, questions: p.questions });
          setDetails(p.details);
          setQuestions(p.questions);
          setSaid("Saved. It shows on the store once the product is published.");
        },
        onError: (e) => {
          if (e instanceof ApiError && e.fields) setErrors(e.fields);
          setSaid(errorMessage(e));
        },
      },
    );
  };

  return (
    <EditorSection id="story" title="Details and questions" description="The facts and answers shoppers look for. Search engines and AI assistants read them too.">
      <div className="grid gap-8">
        <fieldset disabled={off} className="grid gap-3">
          <legend className={LABEL}>Details</legend>
          <p className="text-sm text-muted-foreground">One fact per line, like Material, Lining, Sole, Brim width or Care. Name what it is made of Material or Leather, so Google Shopping can read it.</p>
          {errors.details ? <p className="text-sm text-danger">{errors.details}</p> : null}
          <ul className="grid gap-3">
            {details.map((d, i) => (
              <DetailRow
                key={i}
                index={i}
                detail={d}
                errors={errors}
                onChange={(next) => setDetails(details.map((x, j) => (j === i ? next : x)))}
                onRemove={() => setDetails(details.filter((_, j) => j !== i))}
              />
            ))}
          </ul>
          {details.length < MAX_DETAILS ? (
            <Button type="button" variant="outline" className="h-11 w-fit sm:h-9" onClick={() => setDetails([...details, { label: "", value: "" }])}>
              <Plus aria-hidden strokeWidth={1.5} />
              Add a detail
            </Button>
          ) : (
            <p className="text-sm text-muted-foreground">Twelve details is the most a product takes.</p>
          )}
        </fieldset>

        <fieldset disabled={off} className="grid gap-3">
          <legend className={LABEL}>Questions</legend>
          <p className="text-sm text-muted-foreground">What people ask before buying: fit, care, delivery, pre-orders.</p>
          {errors.questions ? <p className="text-sm text-danger">{errors.questions}</p> : null}
          <ul className="grid gap-4">
            {questions.map((q, i) => (
              <QuestionRow
                key={i}
                index={i}
                question={q}
                errors={errors}
                onChange={(next) => setQuestions(questions.map((x, j) => (j === i ? next : x)))}
                onRemove={() => setQuestions(questions.filter((_, j) => j !== i))}
              />
            ))}
          </ul>
          {questions.length < MAX_QUESTIONS ? (
            <Button type="button" variant="outline" className="h-11 w-fit sm:h-9" onClick={() => setQuestions([...questions, { question: "", answer: "" }])}>
              <Plus aria-hidden strokeWidth={1.5} />
              Add a question
            </Button>
          ) : (
            <p className="text-sm text-muted-foreground">Eight questions is the most a product takes.</p>
          )}
        </fieldset>

        {disabled ? null : (
          <div className="flex flex-wrap items-center gap-3">
            <Button type="button" className="h-11 sm:h-9" disabled={!dirty || update.isPending} onClick={save}>
              {update.isPending ? "Saving" : "Save details and questions"}
            </Button>
            {dirty ? (
              <Button
                type="button"
                variant="ghost"
                className="h-11 sm:h-9"
                disabled={update.isPending}
                onClick={() => {
                  setDetails(base.details);
                  setQuestions(base.questions);
                  setErrors({});
                  setSaid("");
                }}
              >
                Discard
              </Button>
            ) : null}
            {said ? (
              <p role="status" aria-live="polite" className="text-sm text-muted-foreground">
                {said}
              </p>
            ) : null}
          </div>
        )}
      </div>
    </EditorSection>
  );
}

type RowProps<T> = { index: number; errors: Record<string, string>; onChange: (next: T) => void; onRemove: () => void };

function DetailRow({ index, detail, errors, onChange, onRemove }: RowProps<Detail> & { detail: Detail }) {
  const id = useId();
  const labelErr = errors[`details.${index}.label`];
  const valueErr = errors[`details.${index}.value`];
  return (
    <li className="grid gap-2 sm:grid-cols-[minmax(0,12rem)_minmax(0,1fr)_auto] sm:items-start">
      <div className="grid gap-1">
        <label htmlFor={`${id}-l`} className="sr-only">{`Detail ${index + 1} name`}</label>
        <Input id={`${id}-l`} value={detail.label} placeholder="Material" maxLength={40} aria-invalid={!!labelErr} onChange={(e) => onChange({ ...detail, label: e.target.value })} className={INPUT} />
        {labelErr ? <p className="text-xs text-danger">{labelErr}</p> : null}
      </div>
      <div className="grid gap-1">
        <label htmlFor={`${id}-v`} className="sr-only">{`Detail ${index + 1}`}</label>
        <Input id={`${id}-v`} value={detail.value} placeholder="Full grain leather" maxLength={160} aria-invalid={!!valueErr} onChange={(e) => onChange({ ...detail, value: e.target.value })} className={INPUT} />
        {valueErr ? <p className="text-xs text-danger">{valueErr}</p> : null}
      </div>
      <RemoveButton label={`Remove detail ${index + 1}`} onClick={onRemove} />
    </li>
  );
}

function QuestionRow({ index, question, errors, onChange, onRemove }: RowProps<Question> & { question: Question }) {
  const id = useId();
  const qErr = errors[`questions.${index}.question`];
  const aErr = errors[`questions.${index}.answer`];
  return (
    <li className="grid gap-2 border-l border-border pl-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-start">
      <div className="grid gap-2">
        <label htmlFor={`${id}-q`} className="sr-only">{`Question ${index + 1}`}</label>
        <Input id={`${id}-q`} value={question.question} placeholder="Does it run true to size?" maxLength={160} aria-invalid={!!qErr} onChange={(e) => onChange({ ...question, question: e.target.value })} className={INPUT} />
        {qErr ? <p className="text-xs text-danger">{qErr}</p> : null}
        <label htmlFor={`${id}-a`} className="sr-only">{`Answer ${index + 1}`}</label>
        <Textarea id={`${id}-a`} value={question.answer} rows={3} placeholder="Yes. Order your usual size; the felt softens a little with wear." maxLength={800} aria-invalid={!!aErr} onChange={(e) => onChange({ ...question, answer: e.target.value })} className="min-h-20 text-base sm:text-sm" />
        {aErr ? <p className="text-xs text-danger">{aErr}</p> : null}
      </div>
      <RemoveButton label={`Remove question ${index + 1}`} onClick={onRemove} />
    </li>
  );
}

function RemoveButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button type="button" aria-label={label} onClick={onClick} className="inline-flex size-11 items-center justify-center text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring sm:size-9">
      <X aria-hidden className="size-4" strokeWidth={1.5} />
    </button>
  );
}
