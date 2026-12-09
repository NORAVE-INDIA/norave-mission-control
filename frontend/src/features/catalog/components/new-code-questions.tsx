"use client";

import {
  ArrowLeft, ArrowRight, BadgeCheck, Boxes, CalendarClock, CalendarX, Check, IndianRupee, ListChecks, NotebookPen, Pencil, Percent, Repeat,
  ShoppingBag, Sparkles, Ticket, Tickets, UserRound, X, type LucideIcon,
} from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useRef, useState } from "react";

import { DateTimeField } from "@/components/shared/date-time-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { type Answer, Answers, OwnAnswer, StepDots } from "@/components/shared/question-steps";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { duration, ease } from "@/lib/motion";
import { formatPaise } from "@/lib/money";

import { useSaveDiscountCode } from "../api/discounts";
import { codeGives, exampleLine } from "../lib/discount";
import { BLANK, type Draft, MAX, codeText, draftBody, whole } from "../lib/discount-draft";
import { PickSizesDialog } from "./pick-sizes-dialog";

/** The extras a code may need, asked only when ticked. First order only is a tick, so it has no question of its own. */
type Extra = "min" | "uses" | "each" | "start" | "end" | "first" | "creator" | "note";
type Step = "gives" | "amount" | "make" | "code" | "covers" | "extras" | Exclude<Extra, "first"> | "check";

const EXTRAS: readonly (Answer<Extra> & { batch?: false })[] = [
  { value: "min", label: "Needs a smallest bag", hint: "Works only when the bag comes to a set amount or more.", icon: ShoppingBag },
  { value: "uses", label: "A limit on uses in all", hint: "Stops working after it was used a set number of times.", icon: Repeat, batch: false },
  { value: "each", label: "More than one use for each person", hint: "Each person may use it once unless you change it here.", icon: UserRound },
  { value: "start", label: "Starts later", hint: "Works from a date and time you choose, not right away.", icon: CalendarClock },
  { value: "end", label: "Ends on a date", hint: "Stops working at a date and time you choose.", icon: CalendarX },
  { value: "first", label: "First order only", hint: "Only for someone placing their first order.", icon: Sparkles },
  { value: "creator", label: "A creator's code", hint: "Counts the sales it brings for the person who shares it.", icon: BadgeCheck },
  { value: "note", label: "A note for the team", hint: "Something the team should know. Shoppers never see it.", icon: NotebookPen },
];

/** What turning an extra off puts back, so nothing unticked is saved. */
const OFF: Record<Extra, Partial<Draft>> = {
  min: { min_order_rupees: 0 }, uses: { max_uses: null }, each: { max_per_person: 1 }, start: { starts_at: null }, end: { ends_at: null },
  first: { first_order_only: false }, creator: { creator: "" }, note: { note: "" },
};

const KINDS: readonly Answer<Draft["kind"]>[] = [
  { value: "percent", label: "Percent off", hint: "A share off each piece it covers, like 10% off.", icon: Percent },
  { value: "flat", label: "Amount off", hint: "A set number of rupees off the whole order, like ₹500 off.", icon: IndianRupee },
];
const MAKES: readonly Answer<"one" | "batch">[] = [
  { value: "one", label: "One code", hint: "The same code for everyone, like WELCOME10. Good for posts and stories.", icon: Ticket },
  { value: "batch", label: "A batch of codes", hint: "Many codes that work once each, to give one to each person.", icon: Tickets },
];
const COVERS: readonly Answer<Draft["applies_to"]>[] = [
  { value: "all", label: "Every product", hint: "Works on anything in the bag.", icon: Boxes },
  { value: "chosen", label: "Chosen products", hint: "Works only on the products or sizes you pick next.", icon: ListChecks },
];

/** The example price for the live line: the first chosen size's price, else a typical piece. */
const TYPICAL = 249900;
const HOUR = 3600_000;
const FORM = "new-code-question";

const rupees = (n: number) => formatPaise(n * 100);

type NumberQuestionProps = {
  label: string;
  picks: readonly number[];
  icon: LucideIcon;
  word: (n: number) => string;
  hint?: (n: number) => string;
  value: number | null;
  own: string;
  /** The highest number the server takes; typing past it stays at it. */
  max: number;
  onPick: (n: number) => void;
  onOwn: (n: number) => void;
  before?: string;
  after?: string;
  error?: string;
};

/** Quick picks for a number, and "Type your own" under them. */
function NumberQuestion({ label, picks, icon, word, hint, value, own, max, onPick, onOwn, before, after, error }: NumberQuestionProps) {
  const answers = picks.map((n) => ({ value: String(n), label: word(n), hint: hint?.(n), icon }));
  return (
    <div className="grid gap-2">
      <Answers label={label} answers={answers} picked={own === "" && value !== null ? [String(value)] : []} onPick={(v) => onPick(Number(v))} />
      <OwnAnswer aria-label={`${label}, your own`} placeholder="Type your own" inputMode="numeric" value={own} on={own !== ""} invalid={Boolean(error)}
        before={before} after={after} onChange={(e) => onOwn(whole(e.target.value, max))} />
      {error ? <p role="alert" className="text-xs text-danger">{error}</p> : null}
    </div>
  );
}

type Props = { open: boolean; onOpenChange: (open: boolean) => void };

/**
 * A new redeem code, one question at a time (owner, 9 Dec 2026, after the Approval Card): what it gives, how much, one
 * code or a batch, the code, what it covers, then only the extras ticked, and a last look at every answer before it is
 * made. Saved live, like the form it replaces.
 */
export function NewCodeQuestions({ open, onOpenChange }: Props) {
  const [draft, setDraft] = useState<Draft>(BLANK);
  const [extras, setExtras] = useState<Extra[]>([]);
  // What was typed in each "Type your own" box; empty while a quick pick is used.
  const [own, setOwn] = useState<Record<string, string>>({});
  const [at, setAt] = useState(0);
  const [reached, setReached] = useState(0);
  const [dir, setDir] = useState(1);
  const [prices, setPrices] = useState<Record<string, number>>({});
  const [picking, setPicking] = useState(false);
  const save = useSaveDiscountCode();
  // A double tap sends one save; a moved question takes the focus to its heading once it is drawn.
  const saving = useRef(false);
  const moved = useRef(false);
  const reduce = useReducedMotion();
  const batch = draft.batch_size !== null;
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};

  const steps: Step[] = ["gives", "amount", "make", "code", "covers", "extras", ...EXTRAS.flatMap((e) => (e.value !== "first" && extras.includes(e.value) ? [e.value] : [])), "check"];
  const step = steps[Math.min(at, steps.length - 1)];
  const last = step === "check";

  const set = (patch: Partial<Draft>) => {
    if (save.error) save.reset();
    setDraft((d) => ({ ...d, ...patch }));
  };
  // A cleared box shows its placeholder again; 0 is never an answer.
  const typed = (key: string, n: number, patch: Partial<Draft>) => {
    setOwn((o) => ({ ...o, [key]: n === 0 ? "" : String(n) }));
    set(patch);
  };
  const picked = (key: string, patch: Partial<Draft>) => {
    setOwn((o) => ({ ...o, [key]: "" }));
    set(patch);
  };
  const go = (i: number) => {
    const to = Math.max(0, Math.min(i, steps.length - 1));
    moved.current = true;
    setDir(to >= at ? 1 : -1);
    setAt(to);
    setReached((r) => Math.max(r, to));
  };

  const answered: Record<Step, boolean> = {
    gives: true,
    amount: draft.value > 0,
    make: !batch || (draft.batch_size ?? 0) > 0,
    code: draft.code.trim() !== "",
    covers: draft.applies_to === "all" || draft.targets.length > 0,
    extras: true,
    min: draft.min_order_rupees > 0,
    uses: (draft.max_uses ?? 0) > 0,
    each: draft.max_per_person > 1,
    start: draft.starts_at !== null,
    end: draft.ends_at !== null,
    creator: draft.creator.trim() !== "",
    note: draft.note.trim() !== "",
    check: true,
  };

  const toggleExtra = (e: Extra) => {
    const on = !extras.includes(e);
    setExtras((list) => (on ? [...list, e] : list.filter((x) => x !== e)));
    if (!on) return set(OFF[e]);
    if (e === "first") set({ first_order_only: true });
    if (e === "start") set({ starts_at: new Date(Date.now() + HOUR).toISOString() });
    if (e === "end") set({ ends_at: new Date(new Date(draft.starts_at ?? Date.now()).getTime() + 7 * 24 * HOUR).toISOString() });
  };

  const exampleTarget = draft.targets.find((t) => prices[t.variant_id || t.product_id]);
  const examplePrice = exampleTarget ? prices[exampleTarget.variant_id || exampleTarget.product_id] : TYPICAL;
  const example = (value: number) => exampleLine({ kind: draft.kind, value }, examplePrice, exampleTarget?.product_name ?? "piece");

  const submit = () => {
    if (saving.current) return;
    saving.current = true;
    save.mutate(draftBody(draft, null), {
      onSuccess: () => onOpenChange(false),
      onError: () => {
        saving.current = false;
      },
    });
  };

  const next = () => {
    if (last) return submit();
    if (answered[step]) go(at + 1);
  };

  const q = question(step, draft, batch);
  const bodyOf = (s: Step): React.ReactNode => {
    switch (s) {
      case "gives":
        return <Answers label={q.title} answers={KINDS} picked={[draft.kind]} onPick={(k) => k !== draft.kind && picked("amount", { kind: k, value: k === "percent" ? 10 : 500 })} />;
      case "amount":
        return draft.kind === "percent" ? (
          <NumberQuestion label={q.title} picks={[5, 10, 15, 20]} icon={Percent} word={(n) => `${n}% off`} hint={example} value={draft.value} own={own.amount ?? ""}
            onPick={(n) => picked("amount", { value: n })} max={MAX.percent} onOwn={(n) => typed("amount", n, { value: n })} after="%" error={fields.value} />
        ) : (
          <NumberQuestion label={q.title} picks={[200, 500, 1000]} icon={IndianRupee} word={(n) => `${rupees(n)} off`} hint={example} value={draft.value} own={own.amount ?? ""}
            onPick={(n) => picked("amount", { value: n })} max={MAX.flat} onOwn={(n) => typed("amount", n, { value: n })} before="₹" error={fields.value} />
        );
      case "make":
        return (
          <div className="grid gap-5">
            <Answers label={q.title} answers={MAKES} picked={[batch ? "batch" : "one"]}
              onPick={(v) => {
                setExtras((list) => (v === "batch" ? list.filter((x) => x !== "uses") : list));
                picked("make", v === "batch" ? { batch_size: 50, max_uses: 1 } : { batch_size: null, max_uses: null });
              }} />
            {batch ? (
              <div className="grid gap-2">
                <p className="text-sm text-foreground">How many codes?</p>
                <NumberQuestion label="How many codes" picks={[25, 50, 100]} icon={Tickets} word={(n) => `${n} codes`} value={draft.batch_size} own={own.make ?? ""}
                  onPick={(n) => picked("make", { batch_size: n })} max={MAX.batch} onOwn={(n) => typed("make", n, { batch_size: n })} error={fields.batch_size} />
                <p className="text-xs text-muted-foreground">Up to 500 at a time. Each code works once.</p>
              </div>
            ) : null}
          </div>
        );
      case "code":
        return (
          <div className="grid gap-2">
            <Input aria-label={q.title} aria-invalid={Boolean(fields.code) || undefined} value={draft.code} autoComplete="off" spellCheck={false} maxLength={batch ? 15 : 24}
              placeholder={batch ? "DIWALI" : "WELCOME10"} onChange={(e) => set({ code: codeText(e.target.value) })} className="h-12 font-mono text-base tracking-wide" />
            {fields.code ? <p role="alert" className="text-xs text-danger">{fields.code}</p> : null}
            <p className="text-xs text-muted-foreground">
              {batch ? `Each code is this, a dash and 8 letters and numbers, like ${draft.code || "DIWALI"}-7KQ3MZP2.` : "Letters, numbers and dashes. Shoppers type it at checkout."}
            </p>
          </div>
        );
      case "covers":
        return (
          <div className="grid gap-3">
            <Answers label={q.title} answers={COVERS} picked={[draft.applies_to]} onPick={(v) => set({ applies_to: v })} />
            {fields.targets ? <p role="alert" className="text-xs text-danger">{fields.targets}</p> : null}
            {draft.applies_to === "chosen" ? (
              <div className="grid gap-2">
                {draft.targets.length === 0 ? <p className="text-sm text-muted-foreground">No product chosen yet.</p> : null}
                <ul className="grid gap-1" aria-label="Chosen products">
                  {draft.targets.map((t, i) => (
                    <li key={`${t.product_id}:${t.variant_id}`} className="flex min-h-11 items-center justify-between gap-2 border-b border-border text-sm last:border-b-0">
                      <span>
                        {t.product_name || "A product"}
                        <span className="text-muted-foreground">{t.variant_id ? `, ${t.variant_label}` : ", every size"}</span>
                      </span>
                      <Button type="button" variant="ghost" className="size-11" aria-label={`Remove ${t.product_name}${t.variant_id ? ` ${t.variant_label}` : ""}`}
                        onClick={() => set({ targets: draft.targets.filter((_, j) => j !== i) })}>
                        <X aria-hidden strokeWidth={1.5} />
                      </Button>
                    </li>
                  ))}
                </ul>
                <Button type="button" variant="outline" className="h-11 w-fit gap-2 px-4" onClick={() => setPicking(true)}>
                  <ListChecks aria-hidden strokeWidth={1.5} />
                  Choose products
                </Button>
              </div>
            ) : null}
          </div>
        );
      case "extras":
        return <Answers multi label={q.title} answers={EXTRAS.filter((e) => !(batch && e.batch === false))} picked={extras} onPick={toggleExtra} />;
      case "min":
        return (
          <NumberQuestion label={q.title} picks={[1500, 2500, 5000]} icon={ShoppingBag} word={(n) => `${rupees(n)} or more`} value={draft.min_order_rupees} own={own.min ?? ""}
            onPick={(n) => picked("min", { min_order_rupees: n })} max={MAX.min} onOwn={(n) => typed("min", n, { min_order_rupees: n })} before="₹" error={fields.min_order_rupees} />
        );
      case "uses":
        return (
          <NumberQuestion label={q.title} picks={[50, 100, 500]} icon={Repeat} word={(n) => `${n} times`} value={draft.max_uses} own={own.uses ?? ""}
            onPick={(n) => picked("uses", { max_uses: n })} max={MAX.uses} onOwn={(n) => typed("uses", n, { max_uses: n })} error={fields.max_uses} />
        );
      case "each":
        return (
          <NumberQuestion label={q.title} picks={[2, 3, 5]} icon={UserRound} word={(n) => `${n} times`} value={draft.max_per_person} own={own.each ?? ""}
            onPick={(n) => picked("each", { max_per_person: n })} max={MAX.each} onOwn={(n) => typed("each", n, { max_per_person: n })} error={fields.max_per_person} />
        );
      case "start":
        return <DateTimeField label="Starts" value={draft.starts_at ?? ""} onChange={(v) => set({ starts_at: v })} />;
      case "end":
        return (
          <div className="grid gap-2">
            <DateTimeField label="Ends" value={draft.ends_at ?? ""} onChange={(v) => set({ ends_at: v })} invalid={Boolean(fields.ends_at)} />
            {fields.ends_at ? <p role="alert" className="text-xs text-danger">{fields.ends_at}</p> : null}
          </div>
        );
      case "creator":
        return (
          <div className="grid gap-2">
            <Input aria-label={q.title} aria-invalid={Boolean(fields.creator) || undefined} value={draft.creator} maxLength={60} placeholder="Their name"
              onChange={(e) => set({ creator: e.target.value })} className="h-12" />
            {fields.creator ? <p role="alert" className="text-xs text-danger">{fields.creator}</p> : null}
          </div>
        );
      case "note":
        return <Textarea aria-label={q.title} value={draft.note} maxLength={400} rows={3} onChange={(e) => set({ note: e.target.value })} />;
      case "check":
        return <Review draft={draft} batch={batch} extras={extras} steps={steps} fields={fields} example={example(draft.value)} onChange={go} />;
    }
  };

  // Server refusals with no row of their own on the last look are said at the top of it.
  const loose = save.error && !(save.error instanceof ApiError && save.error.fields);

  return (
    <DetailSheet
      open={open}
      onOpenChange={(o) => !save.isPending && onOpenChange(o)}
      title="New code"
      description="A few questions, one at a time. Live as soon as it is made."
      footer={
        <div className="flex flex-wrap items-center justify-between gap-2">
          {at > 0 ? (
            <Button type="button" variant="outline" className="h-11 gap-2 px-4 sm:h-9" disabled={save.isPending} onClick={() => go(at - 1)}>
              <ArrowLeft aria-hidden strokeWidth={1.5} />
              Back
            </Button>
          ) : (
            <span />
          )}
          <div className="flex items-center gap-3">
            {!answered[step] ? <p className="text-xs text-muted-foreground">{q.need}</p> : null}
            <Button type="submit" form={FORM} className="h-11 gap-2 px-4 sm:h-9" disabled={save.isPending || !answered[step]}>
              {last ? <Check aria-hidden strokeWidth={1.75} /> : null}
              {save.isPending ? "Saving" : last ? (batch ? "Make codes" : "Make code") : "Next"}
              {last ? null : <ArrowRight aria-hidden strokeWidth={1.75} />}
            </Button>
          </div>
        </div>
      }
    >
      <fieldset disabled={save.isPending} className="grid gap-4 p-4 sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-xs text-muted-foreground">
            Question {at + 1} of {steps.length}
          </p>
          <StepDots count={steps.length} at={at} reached={reached} onGo={go} />
        </div>
        {loose ? <p role="alert" className="text-sm text-danger">{errorMessage(save.error)}</p> : null}
        <AnimatePresence mode="wait" initial={false} custom={dir}>
          <motion.form
            key={step}
            id={FORM}
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              next();
            }}
            custom={dir}
            initial={reduce ? { opacity: 0 } : { opacity: 0, x: 16 * dir }}
            animate={{ opacity: 1, x: 0 }}
            exit={reduce ? { opacity: 0 } : { opacity: 0, x: -16 * dir }}
            transition={{ duration: duration.fast, ease }}
            className="grid gap-4"
          >
            <div className="grid gap-1">
              <h3
                tabIndex={-1}
                ref={(el) => {
                  if (el && moved.current) {
                    moved.current = false;
                    el.focus({ preventScroll: true });
                  }
                }}
                className="font-display text-xl leading-snug outline-none"
              >
                {q.title}
              </h3>
              <p className="text-sm text-muted-foreground">{q.help}</p>
            </div>
            {bodyOf(step)}
          </motion.form>
        </AnimatePresence>
      </fieldset>
      <PickSizesDialog
        open={picking}
        onOpenChange={setPicking}
        chosen={draft.targets}
        onChange={(targets, seen) => {
          set({ targets });
          setPrices((p) => ({ ...p, ...seen }));
        }}
      />
    </DetailSheet>
  );
}

/** Each question's words: what is asked, a line on how to answer, and what is still missing when Next waits. */
function question(step: Step, draft: Draft, batch: boolean): { title: string; help: string; need: string } {
  switch (step) {
    case "gives":
      return { title: "What should the code give?", help: "Pick how the saving works. You choose how much next.", need: "" };
    case "amount":
      return draft.kind === "percent"
        ? { title: "How much off?", help: "Pick one or type your own, from 1% to 100%. A piece never goes below ₹1.", need: "Pick or type how much." }
        : { title: "How many rupees off the order?", help: "Taken once off the whole bag, in whole rupees.", need: "Pick or type how much." };
    case "make":
      return { title: "One code, or a batch?", help: "A batch makes many codes, each working once, to hand out one by one.", need: "Pick or type how many codes." };
    case "code":
      return batch
        ? { title: "How should the codes start?", help: "A short word shoppers will recognise, like DIWALI.", need: "Type how the codes start." }
        : { title: "What will shoppers type?", help: "Short and easy to remember, like WELCOME10.", need: "Type the code." };
    case "covers":
      return { title: "Which pieces does it work on?", help: "Every product, or only the ones you choose.", need: "Choose at least one product." };
    case "extras":
      return { title: "Anything else?", help: "Tick only what this code needs. Leave them all and it is ready to make.", need: "" };
    case "min":
      return { title: "How big must the bag be?", help: "The code works only when the bag comes to at least this.", need: "Pick or type an amount." };
    case "uses":
      return { title: "How many times can it be used in all?", help: "It stops working after this many paid orders.", need: "Pick or type a number." };
    case "each":
      return { title: "How many times can one person use it?", help: "Pick more than once, or type your own.", need: "Pick or type 2 or more." };
    case "start":
      return { title: "When does it start?", help: "It works from this date and time.", need: "" };
    case "end":
      return { title: "When does it end?", help: "It stops working at this date and time.", need: "" };
    case "creator":
      return { title: "Whose code is it?", help: "Their name, so the sales it brings are counted for them.", need: "Type their name." };
    case "note":
      return { title: "A note for the team", help: "Only the team sees it.", need: "Write the note." };
    case "check":
      return { title: "Ready to make it?", help: "Check each answer, and tap Change to fix one.", need: "" };
  }
}

type ReviewProps = {
  draft: Draft;
  batch: boolean;
  extras: Extra[];
  steps: Step[];
  fields: Record<string, string>;
  example: string;
  onChange: (i: number) => void;
};

/** The last look: every answer in a line, its server refusal under it, and Change back to its question. */
function Review({ draft, batch, extras, steps, fields, example, onChange }: ReviewProps) {
  const extra = (e: Exclude<Extra, "first">): Step => (extras.includes(e) ? e : "extras");
  const rows: { label: string; value: string; step: Step; error?: string }[] = [
    { label: "Gives", value: codeGives(draft), step: "amount", error: fields.value ?? fields.kind },
    { label: batch ? "Codes" : "Code", value: batch ? `${draft.batch_size} codes like ${draft.code}-7KQ3MZP2, each used once` : draft.code, step: batch ? "make" : "code", error: fields.code ?? fields.batch_size },
    { label: "Works on", value: draft.applies_to === "all" ? "Every product" : `${draft.targets.length} chosen`, step: "covers", error: fields.targets ?? fields.applies_to },
    { label: "Smallest bag", value: draft.min_order_rupees > 0 ? `${rupees(draft.min_order_rupees)} or more` : "Any bag", step: extra("min"), error: fields.min_order_rupees },
    { label: "Uses in all", value: batch ? "Once for each code" : draft.max_uses === null ? "No limit" : `Up to ${draft.max_uses}`, step: batch ? "make" : extra("uses"), error: fields.max_uses },
    { label: "Each person", value: draft.max_per_person === 1 ? "Once" : `Up to ${draft.max_per_person} times`, step: extra("each"), error: fields.max_per_person },
    { label: "Starts", value: draft.starts_at ? formatStamp(draft.starts_at) : "As soon as it is made", step: extra("start") },
    { label: "Ends", value: draft.ends_at ? formatStamp(draft.ends_at) : "No end", step: extra("end"), error: fields.ends_at },
    { label: "Who", value: draft.first_order_only ? "First orders only" : "Anyone", step: "extras" },
    { label: "Creator", value: draft.creator.trim() || "The house", step: extra("creator"), error: fields.creator },
    ...(draft.note.trim() ? [{ label: "Note", value: draft.note.trim(), step: "note" as Step, error: fields.note }] : []),
  ];
  return (
    <div className="grid gap-3">
      <p className="text-sm text-foreground">{example}</p>
      <dl className="grid border-t border-border">
        {rows.map((r) => (
          <div key={r.label} className="grid grid-cols-[6.5rem_1fr_auto] items-center gap-3 border-b border-border py-2">
            <dt className="text-xs text-muted-foreground">{r.label}</dt>
            <dd className="min-w-0 text-sm break-words text-foreground">
              {r.value}
              {r.error ? <span role="alert" className="block text-xs text-danger">{r.error}</span> : null}
            </dd>
            <Button type="button" variant="ghost" className="h-11 gap-1.5 px-2 text-xs sm:h-8" aria-label={`Change ${r.label.toLowerCase()}`} onClick={() => onChange(steps.indexOf(r.step))}>
              <Pencil aria-hidden strokeWidth={1.5} className="size-3.5" />
              Change
            </Button>
          </div>
        ))}
      </dl>
    </div>
  );
}
