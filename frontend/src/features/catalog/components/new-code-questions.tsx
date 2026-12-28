"use client";

import { ArrowLeft, ArrowRight, Boxes, Check, IndianRupee, ListChecks, Pencil, Percent, Sparkles, Tickets, X } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useEffect, useRef, useState } from "react";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { type Answer, Answers, NumberQuestion, StepDots } from "@/components/shared/question-steps";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { duration, ease } from "@/lib/motion";

import { type CodePerson, type DiscountCode, useCodeIdeas, useSaveDiscountCode } from "../api/discounts";
import { codeGives, exampleLine } from "../lib/discount";
import { BLANK, type Draft, MAX, WHOS, type Who, codeText, draftBody, rupees, whoPatch } from "../lib/discount-draft";
import { CodeExtras, type Extra, OFF } from "./code-extras";
import { CodeIdeaPicks, StoryQuestion } from "./code-ideas";
import { OfferedSwitch } from "./offered-switch";
import { PickSizesDialog } from "./pick-sizes-dialog";
import { ShopperChoices } from "./shopper-choices";

/**
 * The eight questions, always the same: who it is for first, so the rest follow from it (owner, 9 Dec 2026: "that
 * step should be in the first steps"), then what it gives, what it is for (so the AI can suggest codes), the code,
 * what it covers, and the extras, each opening under its own row on "Anything else?".
 */
type Step = "who" | "gives" | "amount" | "story" | "code" | "covers" | "extras" | "check";
const STEPS: readonly Step[] = ["who", "gives", "amount", "story", "code", "covers", "extras", "check"];

const KINDS: readonly Answer<Draft["kind"]>[] = [
  { value: "percent", label: "Percent off", hint: "A share off each piece it covers, like 10% off.", icon: Percent },
  { value: "flat", label: "Amount off", hint: "A set number of rupees off the whole order, like ₹500 off.", icon: IndianRupee },
];
const COVERS: readonly Answer<Draft["applies_to"]>[] = [
  { value: "all", label: "Every product", hint: "Works on anything in the bag.", icon: Boxes },
  { value: "chosen", label: "Chosen products", hint: "Works only on the products or sizes you pick next.", icon: ListChecks },
];

/** The extras each answer to "Who is it for?" has already settled. */
const HIDDEN: Record<Who, readonly Extra[]> = { new: ["person", "first", "each"], anyone: ["person", "first"], one: ["person", "uses"], batch: ["person", "uses"] };

/** The example price for the live line: the first chosen size's price, else a typical piece. */
const TYPICAL = 249900;
const FORM = "new-code-question";

type Props = { open: boolean; onOpenChange: (open: boolean) => void; onSaved?: (saved: DiscountCode) => void };

/**
 * A new redeem code, one question at a time (owner, 9 Dec 2026, after the Approval Card): what it gives, how much, one
 * code or a batch, the code, what it covers, anything else (each extra opens its choices under it), and a last look
 * at every answer before it is made. Saved live, like the form it replaces.
 */
export function NewCodeQuestions({ open, onOpenChange, onSaved }: Props) {
  const [draft, setDraft] = useState<Draft>(BLANK);
  const [who, setWho] = useState<Who>("anyone");
  const [extras, setExtras] = useState<Extra[]>([]);
  // What was typed in each "Type your own" box; empty while a quick pick is used.
  const [own, setOwn] = useState<Record<string, string>>({});
  const [at, setAt] = useState(0);
  const [reached, setReached] = useState(0);
  const [dir, setDir] = useState(1);
  const [prices, setPrices] = useState<Record<string, number>>({});
  const [picking, setPicking] = useState(false);
  // What the code is for, and the answers the shown ideas were asked from, to tell when they no longer fit.
  const [story, setStory] = useState("");
  const [askedFor, setAskedFor] = useState("");
  const ideas = useCodeIdeas();
  const save = useSaveDiscountCode();
  // A double tap sends one save; a moved question takes the focus to its heading once it is drawn.
  const saving = useRef(false);
  const moved = useRef(false);
  const reduce = useReducedMotion();
  const batch = draft.batch_size !== null;
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};

  const step = STEPS[at];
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
    const to = Math.max(0, Math.min(i, STEPS.length - 1));
    moved.current = true;
    setDir(to >= at ? 1 : -1);
    setAt(to);
    setReached((r) => Math.max(r, to));
  };

  const answered: Record<Step, boolean> = {
    who: who === "new" || who === "anyone" || (who === "one" && draft.for_person !== null) || (who === "batch" && (draft.batch_size ?? 0) > 0),
    gives: true,
    amount: draft.value > 0,
    story: story.trim() !== "",
    code: draft.code.trim() !== "",
    covers: draft.applies_to === "all" || draft.targets.length > 0,
    extras: true,
    check: true,
  };

  const setExtra = (e: Extra, patch: Partial<Draft>) => {
    setExtras((list) => (list.includes(e) ? list : [...list, e]));
    set(patch);
  };
  const removeExtra = (e: Extra) => {
    setExtras((list) => list.filter((x) => x !== e));
    set(OFF[e]);
  };

  const exampleTarget = draft.targets.find((t) => prices[t.variant_id || t.product_id]);
  const examplePrice = exampleTarget ? prices[exampleTarget.variant_id || exampleTarget.product_id] : TYPICAL;
  const example = (value: number) => exampleLine({ kind: draft.kind, value }, examplePrice, exampleTarget?.product_name ?? "piece");

  const submit = () => {
    if (saving.current) return;
    saving.current = true;
    save.mutate(draftBody(draft, null), {
      onSuccess: (saved) => {
        onSaved?.(saved);
        onOpenChange(false);
      },
      onError: () => {
        saving.current = false;
      },
    });
  };

  const ask = { kind: draft.kind, value: draft.value, batch_size: draft.batch_size, story: story.trim() };
  const askKey = JSON.stringify(ask);
  const suggest = () => {
    if (ideas.isPending || !ask.story) return;
    setAskedFor(askKey);
    ideas.mutate(ask);
  };

  const next = () => {
    if (last) return submit();
    if (!answered[step]) return;
    if (step === "story") suggest();
    go(at + 1);
  };
  // A question sliding out keeps the props it last had; a quick second Next on it must move from where the person is now.
  const latestNext = useRef(next);
  useEffect(() => {
    latestNext.current = next;
  });

  // Who it is for decides the rest: a batch has no limit in all and is never kept for one shopper; a code for one
  // shopper is theirs alone, so a limit in all says nothing more than the uses for each person.
  const pickWho = (w: Who) => {
    if (w === who) return;
    setWho(w);
    const gone: readonly Extra[] = HIDDEN[w];
    setExtras((list) => list.filter((x) => x !== "first" && !gone.includes(x)));
    picked("make", { ...(w === "one" ? OFF.uses : {}), ...whoPatch(w, who) });
  };
  const pickPerson = (p: CodePerson) => {
    set({ for_person: p });
    // What the code is for starts with their first name, so the AI's ideas use it.
    const first = (p.name || "").trim().split(/\s+/)[0];
    if (first && !story.trim()) setStory(`A code for ${first}`);
  };

  const q = question(step, draft, who, Boolean(ideas.data?.ideas.length) || ideas.isPending);
  const bodyOf = (s: Step): React.ReactNode => {
    switch (s) {
      case "who":
        return (
          <div className="grid gap-5">
            <Answers label={q.title} answers={WHOS} picked={[who]} onPick={pickWho} />
            {who === "new" || who === "anyone" ? <OfferedSwitch on={draft.offered} onChange={(v) => set({ offered: v })} /> : null}
            {who === "one" ? (
              <div className="grid gap-2">
                <p className="text-sm text-foreground">Which shopper?</p>
                <ShopperChoices first="" chosen={draft.for_person} onPick={pickPerson} />
                {fields.for_customer_id ? <p role="alert" className="text-xs text-danger">{fields.for_customer_id}</p> : null}
              </div>
            ) : null}
            {who === "batch" ? (
              <div className="grid gap-2">
                <p className="text-sm text-foreground">How many codes?</p>
                <NumberQuestion label="How many codes" picks={[25, 50, 100]} icon={Tickets} word={(n) => `${n} codes`} value={draft.batch_size} own={own.make ?? ""}
                  onPick={(n) => picked("make", { batch_size: n })} max={MAX.batch} onOwn={(n) => typed("make", n, { batch_size: n })} error={fields.batch_size} />
                <p className="text-xs text-muted-foreground">Up to 500 at a time. Each code works once.</p>
              </div>
            ) : null}
          </div>
        );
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
      case "story":
        return (
          <StoryQuestion label={q.title} story={story} onStory={setStory}
            onSelf={() => {
              ideas.reset();
              go(STEPS.indexOf("code"));
            }} />
        );
      case "code":
        return (
          <div className="grid gap-2">
            <CodeIdeaPicks label={q.title} ideas={ideas.data?.ideas} pending={ideas.isPending} error={ideas.error} stale={askedFor !== askKey} code={draft.code}
              onPick={(c) => set({ code: codeText(c).slice(0, batch ? 15 : 24) })} onAgain={suggest} />
            {ideas.data?.ideas.length || ideas.isPending ? <p className="pt-2 text-sm text-foreground">Or type your own</p> : null}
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
        return (
          <CodeExtras label={q.title} draft={draft} batch={batch} extras={extras} fields={fields} onSet={setExtra} onRemove={removeExtra} heard={ideas.data?.name ?? ""}
            hide={HIDDEN[who]} />
        );
      case "check":
        return <Review draft={draft} batch={batch} fields={fields} example={example(draft.value)} onChange={(s) => go(STEPS.indexOf(s))} />;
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
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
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
              {last ? <Check aria-hidden strokeWidth={1.75} /> : step === "story" ? <Sparkles aria-hidden strokeWidth={1.5} /> : null}
              {save.isPending ? "Saving" : last ? (batch ? "Make codes" : "Make code") : step === "story" ? "Suggest codes" : "Next"}
              {last || step === "story" ? null : <ArrowRight aria-hidden strokeWidth={1.75} />}
            </Button>
          </div>
        </div>
      }
    >
      <fieldset disabled={save.isPending} className="grid gap-4 p-4 sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-xs text-muted-foreground">
            Question {at + 1} of {STEPS.length}
          </p>
          <StepDots count={STEPS.length} at={at} reached={reached} onGo={go} />
        </div>
        {loose ? <p role="alert" className="text-sm text-danger">{errorMessage(save.error)}</p> : null}
        <AnimatePresence mode="wait" initial={false} custom={dir}>
          <motion.form
            key={step}
            id={FORM}
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              latestNext.current();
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
function question(step: Step, draft: Draft, who: Who, ideas: boolean): { title: string; help: string; need: string } {
  const batch = who === "batch";
  switch (step) {
    case "who":
      return {
        title: "Who is it for?",
        help: "An order takes one code. When several fit a shopper, the bag names the one that saves the most.",
        need: who === "one" ? "Choose the shopper." : "Pick or type how many codes.",
      };
    case "gives":
      return { title: "What should the code give?", help: "Pick how the saving works. You choose how much next.", need: "" };
    case "amount":
      return draft.kind === "percent"
        ? { title: "How much off?", help: "Pick one or type your own, from 1% to 100%. A piece never goes below ₹1.", need: "Pick or type how much." }
        : { title: "How many rupees off the order?", help: "Taken once off the whole bag, in whole rupees.", need: "Pick or type how much." };
    case "story":
      return {
        title: "What is it for?",
        help: "Say or type who or what it is for, like a friend's name and the occasion. The AI suggests codes from this and your answers so far.",
        need: "Say or type what it is for, or set it up yourself.",
      };
    case "code":
      return batch
        ? { title: "How should the codes start?", help: ideas ? "Pick an idea or type your own." : "A short word shoppers will recognise, like DIWALI.", need: "Type how the codes start." }
        : { title: "What will shoppers type?", help: ideas ? "Pick an idea or type your own." : "Short and easy to remember, like WELCOME10.", need: "Type the code." };
    case "covers":
      return { title: "Which pieces does it work on?", help: "Every product, or only the ones you choose.", need: "Choose at least one product." };
    case "extras":
      return { title: "Anything else?", help: "Tap what this code needs and choose under it. Leave them all and it is ready to make.", need: "" };
    case "check":
      return { title: "Ready to make it?", help: "Check each answer, and tap Change to fix one.", need: "" };
  }
}

type ReviewProps = {
  draft: Draft;
  batch: boolean;
  fields: Record<string, string>;
  example: string;
  onChange: (step: Step) => void;
};

/** Who may use the code, in one line: "Everyone", "New shoppers, on their first order", or "Only Riya Sharma, signed in as riya@…". */
function whoWords(draft: Draft): string {
  const p = draft.for_person;
  const who = p ? `Only ${p.name ? `${p.name}, signed in as ${p.email}` : p.email}` : draft.first_order_only ? "New shoppers, on their first order" : "Everyone";
  return p && draft.first_order_only ? `${who}, on a first order` : who;
}

/** The last look: every answer in a line, its server refusal under it, and Change back to its question. */
function Review({ draft, batch, fields, example, onChange }: ReviewProps) {
  const rows: { label: string; value: string; step: Step; error?: string }[] = [
    { label: "Gives", value: codeGives(draft), step: "amount", error: fields.value ?? fields.kind },
    { label: batch ? "Codes" : "Code", value: batch ? `${draft.batch_size} codes like ${draft.code}-7KQ3MZP2, each used once` : draft.code, step: batch ? "who" : "code", error: fields.code ?? fields.batch_size },
    { label: "Works on", value: draft.applies_to === "all" ? "Every product" : `${draft.targets.length} chosen`, step: "covers", error: fields.targets ?? fields.applies_to },
    { label: "Smallest bag", value: draft.min_order_rupees > 0 ? `${rupees(draft.min_order_rupees)} or more` : "Any bag", step: "extras", error: fields.min_order_rupees },
    // A code for one shopper has no limit in all: their own uses are its limit.
    ...(draft.for_person ? [] : [{ label: "Uses in all", value: batch ? "Once for each code" : draft.max_uses === null ? "No limit" : `Up to ${draft.max_uses}`, step: (batch ? "who" : "extras") as Step, error: fields.max_uses }]),
    { label: "Each person", value: draft.max_per_person === 1 ? "Once" : `Up to ${draft.max_per_person} times`, step: "extras", error: fields.max_per_person },
    { label: "Starts", value: draft.starts_at ? formatStamp(draft.starts_at) : "As soon as it is made", step: "extras" },
    { label: "Ends", value: draft.ends_at ? formatStamp(draft.ends_at) : "No end", step: "extras", error: fields.ends_at },
    { label: "Who", value: whoWords(draft), step: "who", error: fields.for_customer_id },
    ...(batch || draft.for_person ? [] : [{ label: "In the bag", value: draft.offered ? "Shown to shoppers who can use it" : "Not shown", step: "who" as Step }]),
    { label: "Creator", value: draft.creator.trim() || "The house", step: "extras", error: fields.creator },
    ...(draft.note.trim() ? [{ label: "Note", value: draft.note.trim(), step: "extras" as Step, error: fields.note }] : []),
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
            <Button type="button" variant="ghost" className="h-11 gap-1.5 px-2 text-xs sm:h-8" aria-label={`Change ${r.label.toLowerCase()}`} onClick={() => onChange(r.step)}>
              <Pencil aria-hidden strokeWidth={1.5} className="size-3.5" />
              Change
            </Button>
          </div>
        ))}
      </dl>
    </div>
  );
}
