"use client";

import { BadgeCheck, CalendarClock, CalendarX, Check, NotebookPen, Repeat, ShoppingBag, Sparkles, UserCheck, UserRound, X, type LucideIcon } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useId, useState } from "react";

import { DateTimeField } from "@/components/shared/date-time-field";
import { type Answer, AnswerRow, NumberQuestion } from "@/components/shared/question-steps";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { formatStamp } from "@/lib/format";
import { duration, ease } from "@/lib/motion";

import { type Draft, MAX, rupees } from "../lib/discount-draft";
import { ShopperChoices } from "./shopper-choices";

/** The extras a code may need. First order only is a tick; every other one opens its choices under it. */
export type Extra = "person" | "min" | "uses" | "each" | "start" | "end" | "first" | "creator" | "note";

const EXTRAS: readonly (Answer<Extra> & { batch?: false })[] = [
  { value: "person", label: "Only for one shopper", hint: "Only the shopper you choose can use it, signed in with their account. We email them the code.", icon: UserCheck, batch: false },
  { value: "min", label: "Needs a smallest bag", hint: "Works only when the bag comes to a set amount or more.", icon: ShoppingBag },
  { value: "uses", label: "A limit on uses in all", hint: "Stops working after it was used a set number of times.", icon: Repeat, batch: false },
  { value: "each", label: "More than one use for each person", hint: "Each person may use it once unless you change it here.", icon: UserRound },
  { value: "start", label: "Starts later", hint: "Works from a date and time you choose, not right away.", icon: CalendarClock },
  { value: "end", label: "Ends on a date", hint: "Stops working at a date and time you choose.", icon: CalendarX },
  { value: "first", label: "First order only", hint: "Only for someone placing their first order.", icon: Sparkles },
  { value: "creator", label: "A creator's code", hint: "Counts the sales it brings for the person who shares it.", icon: BadgeCheck },
  { value: "note", label: "A note for the team", hint: "Something the team should know. Shoppers never see it.", icon: NotebookPen },
];

/** What taking an extra off puts back, so nothing unticked is saved. */
export const OFF: Record<Extra, Partial<Draft>> = {
  person: { for_person: null },
  min: { min_order_rupees: 0 }, uses: { max_uses: null }, each: { max_per_person: 1 }, start: { starts_at: null }, end: { ends_at: null },
  first: { first_order_only: false }, creator: { creator: "" }, note: { note: "" },
};

/** The server field each extra is checked under, so a refusal shows on its own line. */
const FIELD: Record<Extra, string> = {
  person: "for_customer_id",
  min: "min_order_rupees", uses: "max_uses", each: "max_per_person", start: "starts_at", end: "ends_at", first: "first_order_only", creator: "creator", note: "note",
};

const HOUR = 3600_000;

/** An extra's line once it is set: the chosen value in place of "a set amount" (owner, 9 Dec 2026). */
function said(e: Extra, d: Draft): string {
  switch (e) {
    case "person":
      return d.for_person ? `Only ${d.for_person.name || d.for_person.email} can use it, signed in as ${d.for_person.email}.` : "";
    case "min":
      return `Works only when the bag comes to ${rupees(d.min_order_rupees)} or more.`;
    case "uses":
      return `Stops working after ${d.max_uses} ${d.max_uses === 1 ? "use" : "uses"} in all.`;
    case "each":
      return d.max_per_person === 1 ? "Each person may use it once." : `Each person may use it up to ${d.max_per_person} times.`;
    case "start":
      return d.starts_at ? `Works from ${formatStamp(d.starts_at)}.` : "";
    case "end":
      return d.ends_at ? `Stops working at ${formatStamp(d.ends_at)}.` : "";
    case "first":
      return "Only for someone placing their first order.";
    case "creator":
      return `Counts the sales it brings for ${d.creator.trim()}.`;
    case "note":
      return `Note: ${d.note.trim()}`;
  }
}

type Props = {
  label: string;
  draft: Draft;
  batch: boolean;
  extras: Extra[];
  fields: Record<string, string>;
  onSet: (e: Extra, patch: Partial<Draft>) => void;
  onRemove: (e: Extra) => void;
  /** A name heard in what the code is for, to start the shopper search with. */
  heard?: string;
  /** Extras an earlier answer already settled (who the code is for), left off the list. */
  hide?: readonly Extra[];
};

/**
 * "Anything else?" (owner, 9 Dec 2026): tap an extra and its choices open under it; a quick pick saves and closes it,
 * and its line then says the value. Typed answers, dates and words close with Done or Enter. A set extra opens again
 * to change it, with Not needed to take it off.
 */
export function CodeExtras({ label, draft, batch, extras, fields, onSet, onRemove, heard = "", hide = [] }: Props) {
  const [open, setOpen] = useState<Extra | null>(null);
  const reduce = useReducedMotion();
  const base = useId();
  // Focus goes back to the row, so a keyboard user is never dropped when its choices close.
  const close = (e: Extra) => {
    document.getElementById(`${base}-${e}`)?.focus();
    setOpen(null);
  };
  return (
    <div role="group" aria-label={label} data-answers className="grid gap-2">
      {EXTRAS.filter((x) => !(batch && x.batch === false) && !hide.includes(x.value)).map((x) => {
        const on = extras.includes(x.value);
        const answer = { ...x, hint: on ? said(x.value, draft) : x.value === "person" && heard ? `Find ${heard} among your shoppers and keep the code for them alone.` : x.hint };
        const error = fields[FIELD[x.value]];
        if (x.value === "first") {
          return <AnswerRow key={x.value} answer={answer} on={on} multi onPick={() => (on ? onRemove("first") : onSet("first", { first_order_only: true }))} />;
        }
        return (
          <div key={x.value} className="grid gap-2">
            <AnswerRow id={`${base}-${x.value}`} controls={`${base}-${x.value}-choices`} answer={answer} on={on} multi expanded={open === x.value} onPick={() => setOpen(open === x.value ? null : x.value)} />
            {error ? <p role="alert" className="text-xs text-danger">{error}</p> : null}
            <AnimatePresence initial={false}>
              {open === x.value ? (
                <motion.div
                  key="choices"
                  id={`${base}-${x.value}-choices`}
                  initial={reduce ? { opacity: 0 } : { opacity: 0, height: 0 }}
                  animate={reduce ? { opacity: 1 } : { opacity: 1, height: "auto" }}
                  exit={reduce ? { opacity: 0 } : { opacity: 0, height: 0 }}
                  transition={{ duration: duration.fast, ease }}
                  className="overflow-hidden"
                >
                  <div className="ml-4 grid gap-2 border-l border-border p-1 pl-4">
                    <Choices
                      extra={x.value}
                      draft={draft}
                      heard={heard}
                      on={on}
                      onDone={(patch) => {
                        onSet(x.value, patch);
                        close(x.value);
                      }}
                      onRemove={() => {
                        onRemove(x.value);
                        close(x.value);
                      }}
                    />
                  </div>
                </motion.div>
              ) : null}
            </AnimatePresence>
          </div>
        );
      })}
    </div>
  );
}

type ChoicesProps = { extra: Extra; draft: Draft; heard: string; on: boolean; onDone: (patch: Partial<Draft>) => void; onRemove: () => void };

/** The choices of one extra, opened under its row. */
function Choices({ extra, draft, heard, on, onDone, onRemove }: ChoicesProps) {
  const foot = { on, onRemove };
  switch (extra) {
    case "person":
      return (
        <>
          <ShopperChoices first={draft.for_person ? "" : heard} chosen={draft.for_person} onPick={(p) => onDone({ for_person: p })} />
          <Foot {...foot} />
        </>
      );
    case "min":
      return <NumberChoices label="How big must the bag be?" picks={[1500, 2500, 5000]} icon={ShoppingBag} word={(n) => `${rupees(n)} or more`} value={on ? draft.min_order_rupees : null}
        max={MAX.min} before="₹" onDone={(n) => onDone({ min_order_rupees: n })} {...foot} />;
    case "uses":
      return <NumberChoices label="How many times in all?" picks={[50, 100, 500]} icon={Repeat} word={(n) => `${n} times`} value={on ? draft.max_uses : null}
        max={MAX.uses} onDone={(n) => onDone({ max_uses: n })} {...foot} />;
    case "each":
      return <NumberChoices label="How many times for each person?" picks={[2, 3, 5]} icon={UserRound} word={(n) => `${n} times`} value={on ? draft.max_per_person : null}
        max={MAX.each} onDone={(n) => onDone({ max_per_person: n })} {...foot} />;
    case "start":
      return <DateChoices label="Starts" first={draft.starts_at} from={null} ahead={HOUR} onDone={(v) => onDone({ starts_at: v })} {...foot} />;
    case "end":
      return <DateChoices label="Ends" first={draft.ends_at} from={draft.starts_at} ahead={7 * 24 * HOUR} onDone={(v) => onDone({ ends_at: v })} {...foot} />;
    case "creator":
      return <WordChoices label="Their name" first={draft.creator} max={60} onDone={(v) => onDone({ creator: v })} {...foot} />;
    case "note":
      return <WordChoices label="The note" first={draft.note} max={400} long onDone={(v) => onDone({ note: v })} {...foot} />;
    case "first":
      return null;
  }
}

type FootProps = { on: boolean; onRemove: () => void; onDone?: () => void; ready?: boolean };

/** Not needed takes a set extra off; Done saves a typed answer. */
function Foot({ on, onRemove, onDone, ready = true }: FootProps) {
  if (!on && !onDone) return null;
  return (
    <div className="flex flex-wrap justify-end gap-2">
      {on ? (
        <Button type="button" variant="ghost" className="h-11 gap-1.5 px-3 sm:h-9" onClick={onRemove}>
          <X aria-hidden strokeWidth={1.5} />
          Not needed
        </Button>
      ) : null}
      {onDone ? (
        <Button type="button" variant="outline" className="h-11 gap-1.5 px-3 sm:h-9" disabled={!ready} onClick={onDone}>
          <Check aria-hidden strokeWidth={1.75} />
          Done
        </Button>
      ) : null}
    </div>
  );
}

type NumberChoicesProps = {
  label: string;
  picks: readonly number[];
  icon: LucideIcon;
  word: (n: number) => string;
  value: number | null;
  max: number;
  before?: string;
  on: boolean;
  onDone: (n: number) => void;
  onRemove: () => void;
};

/** Quick picks save at once; a typed number saves with Done or Enter. */
function NumberChoices({ on, onDone, onRemove, ...q }: NumberChoicesProps) {
  const [own, setOwn] = useState("");
  const done = () => own !== "" && onDone(Number(own));
  return (
    <>
      <NumberQuestion {...q} own={own} onPick={onDone} onOwn={(n) => setOwn(n === 0 ? "" : String(n))} onEnter={done} />
      <Foot on={on} onRemove={onRemove} onDone={own !== "" ? done : undefined} />
    </>
  );
}

type DateChoicesProps = {
  label: string;
  first: string | null;
  /** With nothing set yet it starts ahead of this time (now when null): an hour for a start, a week after it for an end. */
  from: string | null;
  ahead: number;
  on: boolean;
  onDone: (v: string) => void;
  onRemove: () => void;
};

/** A date and time, saved with Done. */
function DateChoices({ label, first, from, ahead, on, onDone, onRemove }: DateChoicesProps) {
  const [v, setV] = useState(() => first ?? new Date((from ? Date.parse(from) : Date.now()) + ahead).toISOString());
  return (
    <>
      <DateTimeField label={label} value={v} onChange={setV} />
      <Foot on={on} onRemove={onRemove} onDone={() => onDone(v)} ready={v !== ""} />
    </>
  );
}

type WordChoicesProps = { label: string; first: string; max: number; long?: boolean; on: boolean; onDone: (v: string) => void; onRemove: () => void };

/** A name or a note, saved with Done (or Enter for a name). */
function WordChoices({ label, first, max, long = false, on, onDone, onRemove }: WordChoicesProps) {
  const [v, setV] = useState(first);
  const ready = v.trim() !== "";
  return (
    <>
      {long ? (
        <Textarea aria-label={label} value={v} maxLength={max} rows={3} onChange={(e) => setV(e.target.value)} />
      ) : (
        <Input
          aria-label={label}
          value={v}
          maxLength={max}
          placeholder="Their name"
          onChange={(e) => setV(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              if (ready) onDone(v.trim());
            }
          }}
          className="h-11"
        />
      )}
      <Foot on={on} onRemove={onRemove} onDone={() => onDone(v.trim())} ready={ready} />
    </>
  );
}
