"use client";

import { Plus } from "lucide-react";
import { useId, useState } from "react";

import { type Question, QuestionsField, RemoveButton } from "@/components/shared/questions-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useUpdateProduct } from "../api/hooks";
import type { Product } from "../api/schemas";
import { EditorSection } from "./editor-section";

type Detail = Product["details"][number];

/** Limits the server keeps. */
const MAX_DETAILS = 12;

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
          <QuestionsField value={questions} field="questions" errors={errors} onChange={setQuestions} full="Eight questions is the most a product takes." />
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
