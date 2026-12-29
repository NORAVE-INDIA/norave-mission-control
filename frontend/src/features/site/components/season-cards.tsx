"use client";

import { ArrowUpRight, CalendarCheck, CalendarDays, Lamp, LampDesk, Lightbulb, Mars, Monitor, PartyPopper, Smartphone, Sparkles, Store, TreePine, Type, Venus, X, type LucideIcon } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import Link from "next/link";
import { useId, useRef, useState, type ReactNode } from "react";

import { aiFor } from "@/components/shared/ai-words";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { DateTimeField } from "@/components/shared/date-time-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { restoreFor } from "@/components/shared/restore-default";
import { Reveal } from "@/components/shared/reveal";
import { StoreLinkField } from "@/components/shared/store-link-field";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { useSession } from "@/features/auth/components/session-provider";
import { NewsPart } from "@/features/news/components/news-bits";
import { checkMarkdown } from "@/lib/markdown";
import { duration, ease, easeInOut } from "@/lib/motion";

import type { Season } from "../api/schemas";
import type { BrandErrors } from "../lib/brand-form";
import { LOOKS, SEASON_MAX, seasonLine, usualDates, type SeasonLook } from "../lib/season-form";
import { PreviewButton } from "./preview-button";

const CHOICES = [
  { value: "off", label: "Off", icon: Store },
  { value: "christmas", label: "Christmas", icon: TreePine },
  { value: "new_year", label: "New Year", icon: PartyPopper },
  { value: "dates", label: "By dates", icon: CalendarDays },
] as const satisfies readonly { value: Season["look"]; label: string; icon: LucideIcon }[];

const STRENGTHS = [
  { value: "full", label: "Full", icon: Lamp, description: "Every light, with their movement." },
  { value: "quiet", label: "Quiet", icon: LampDesk, description: "Fewer lights, and nothing travels or follows." },
] as const satisfies readonly { value: Season["strength"]; label: string; icon: LucideIcon; description: string }[];

/** Which side a preview opens. */
const SIDES = [
  { value: "men", label: "Men's side", icon: Mars },
  { value: "women", label: "Women's side", icon: Venus },
] as const;

const PLACES = [
  { key: "home", label: "Home page", text: "The lit window at the top, when the home page opens with the hat. On the women's page, strands of pearls and lamps at the top, and pearls and small bows on the first Lookbook photo." },
  { key: "rail", label: "Trending rail", text: "Fairy lights wound round the rail that sway as it turns, with fir at Christmas. Pearls on the women's side." },
  { key: "product", label: "Products", text: "Light behind the photos, and behind each piece and collection in the shop. Small charms hang from a few pieces on the women's side." },
  { key: "buttons", label: "Buttons", text: "A warm edge on the main buttons and the phone dock, and a light that travels to the bag." },
  { key: "header", label: "Header and ribbon", text: "The ribbon and its bow across the top corner of every page, and a thin line that grows as people read." },
] as const satisfies readonly { key: keyof Season["where"]; label: string; text: string }[];

const PIECE = "/products/";
const slugOf = (href: string) => (href.startsWith(PIECE) ? href.slice(PIECE.length) : "");

type PreviewProps = Omit<React.ComponentProps<typeof PreviewButton>, "look" | "women" | "phone" | "label" | "icon">;
type Props = {
  values: Season;
  errors: BrandErrors;
  /** The person may not change anything here, or a save is running. */
  disabled: boolean;
  canEdit: boolean;
  onChange: (next: Season) => void;
};

/** Whether this person moves the season, and why not when they may not (the server refuses them too). */
function useSeasonRole(canEdit: boolean, disabled: boolean) {
  const runs = useSession().can("store.design");
  return { shut: disabled || !runs, note: runs && canEdit ? null : canEdit ? "Only owners and admins switch a season on or change its dates. You can change its words." : "Owners and admins run the season. Editors change its words." };
}

const Note = ({ children }: { children: ReactNode }) => <p className="text-sm text-pretty text-muted-foreground">{children}</p>;

/** The look by hand or by its dates, how strong it is, and a preview of each look. */
export function SeasonLookCard({ values, errors, disabled, canEdit, onChange, preview }: Props & { preview: PreviewProps }) {
  const id = useId();
  const { shut, note } = useSeasonRole(canEdit, disabled);
  const [side, setSide] = useState<(typeof SIDES)[number]["value"]>("men");
  // With the look kept off her side there is nothing to see there.
  const open = { ...preview, women: side === "women" && !values.men_only };
  const now = new Date();
  const dateErrors = LOOKS.some((l) => errors[`season.${l.id}.from`] || errors[`season.${l.id}.to`]);
  const noDates = LOOKS.every((l) => !values[l.id].from && !values[l.id].to);
  const problem = errors.season ?? errors["season.look"];
  return (
    <section id="season" aria-labelledby="season-title" className="scroll-mt-20 border border-border bg-background">
      <header className="border-b border-border px-4 py-3 sm:px-5">
        <h2 id="season-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Sparkles} />Season look</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">Dresses the whole store for Christmas or New Year, by hand or by itself on the dates.</p>
      </header>
      <NewsPart row="season" part="season" className="@container grid gap-5 p-4 sm:p-5">
        <div data-site-field="season" tabIndex={-1} className="grid gap-2 outline-none">
          <ChoiceToggle
            label="Season look"
            options={CHOICES}
            value={values.look}
            disabled={shut}
            // By dates with no dates yet starts from the usual ones, so the choice works at once.
            onChange={(look) => onChange({ ...values, look, ...(look === "dates" && noDates ? usualDates(now) : {}) })}
            describedBy={`${id}-says`}
            className="@xl:grid-cols-4"
          />
          <p id={`${id}-says`} className="text-sm text-pretty text-foreground">{seasonLine(values, now)}. <span className="text-muted-foreground">It changes when you publish.</span></p>
          <div role="alert" className="text-sm text-danger empty:hidden"><Reveal show={Boolean(problem)}>{problem}</Reveal></div>
          {note ? <Note>{note}</Note> : null}
        </div>
        <Reveal show={values.look === "dates" || dateErrors} className="-mx-1 px-1">
          <div className="grid gap-5 pb-1">
            {LOOKS.map((l) => (
              <LookDates key={l.id} name={l.name} field={`season.${l.id}`} value={values[l.id]} errors={errors} disabled={shut} onChange={(dates) => onChange({ ...values, [l.id]: dates })} />
            ))}
            <Button type="button" variant="outline" className="h-11 justify-self-start px-3 sm:h-9" disabled={shut} onClick={() => onChange({ ...values, ...usualDates(now) })}>
              <CalendarCheck aria-hidden strokeWidth={1.5} />
              Use the usual dates
            </Button>
          </div>
        </Reveal>
        <div className="grid gap-2">
          <p className="text-sm font-medium text-foreground">How strong</p>
          <ChoiceToggle label="How strong the lights are" options={STRENGTHS} value={values.strength} disabled={shut} onChange={(strength) => onChange({ ...values, strength })} />
          <div role="alert" className="text-sm text-danger empty:hidden"><Reveal show={Boolean(errors["season.strength"])}>{errors["season.strength"]}</Reveal></div>
        </div>
        <div className="border-t border-border pt-2">
          <SwitchRow label="On the women's side too" text="Her pages wear the look in their own way, with pearls, rose ribbons and their own words below. Off, they stay as they are every day." checked={!values.men_only} disabled={shut} onChange={(on) => onChange({ ...values, men_only: !on })} />
        </div>
        {canEdit ? (
          <div className="grid gap-2 border-t border-border pt-4">
            <p className="text-sm font-medium text-foreground">See it before shoppers do</p>
            <Reveal show={!values.men_only} className="-mx-1 -mb-2 px-1 pt-1 pb-3">
              <ChoiceToggle label="Which side to open" options={SIDES} value={side} onChange={setSide} />
            </Reveal>
            <div className="grid gap-x-8 gap-y-2 @xl:grid-cols-2">
              {LOOKS.map((l) => (
                <div key={l.id} role="group" aria-label={`Preview ${l.name}`} className="flex items-center gap-2">
                  <p aria-hidden className="w-18 shrink-0 text-sm text-muted-foreground">{l.name}</p>
                  <PreviewButton {...open} look={l.id} label="Computer" icon={Monitor} />
                  <PreviewButton {...open} look={l.id} phone label="Phone" icon={Smartphone} />
                </div>
              ))}
              <div role="group" aria-label="Play midnight" className="flex items-center gap-2">
                <p aria-hidden className="w-18 shrink-0 text-sm text-muted-foreground">Midnight</p>
                <PreviewButton {...open} look="midnight" label="Computer" icon={Monitor} />
                <PreviewButton {...open} look="midnight" phone label="Phone" icon={Smartphone} />
              </div>
            </div>
            <Note>Opens the store with your saved changes in that look, whatever the dates say. Midnight opens at Christmas and turns to the New Year a few seconds later. Only you see it.</Note>
          </div>
        ) : null}
        <nav aria-label="Related screens" className="flex flex-wrap gap-x-5 border-t border-border pt-2">
          <OutLink href="/pages/home">Home page sections</OutLink>
          <OutLink href="/live">Who is on the store now</OutLink>
        </nav>
      </NewsPart>
    </section>
  );
}

export function OutLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <Link href={href} className="inline-flex min-h-11 items-center gap-1.5 text-sm text-foreground underline-offset-4 outline-none hover:underline focus-visible:underline sm:min-h-9">
      {children}
      <ArrowUpRight aria-hidden strokeWidth={1.5} className="size-3.5 text-muted-foreground" />
    </Link>
  );
}

type DatesProps = { name: string; field: string; value: Season[SeasonLook]; errors: BrandErrors; disabled: boolean; onChange: (next: Season[SeasonLook]) => void };

function LookDates({ name, field, value, errors, disabled, onChange }: DatesProps) {
  const base = useId();
  const group = useRef<HTMLDivElement>(null);
  const set = Boolean(value.from || value.to);
  const clear = () => {
    // The button leaves with the dates, so the keyboard stays in this look.
    group.current?.focus();
    onChange({ from: "", to: "" });
  };
  return (
    <div ref={group} tabIndex={-1} role="group" aria-labelledby={`${base}-name`} className="grid gap-3 border-t border-border pt-3 outline-none">
      <div className="flex min-h-11 items-center justify-between gap-3 sm:min-h-9">
        <p id={`${base}-name`} className="text-[0.65rem] tracking-label text-muted-foreground uppercase">{name}</p>
        <AnimatePresence mode="wait" initial={false}>
          <motion.div key={set ? "clear" : "none"} initial={{ opacity: 0 }} animate={{ opacity: 1, transition: { duration: duration.fast, ease } }} exit={{ opacity: 0, transition: { duration: duration.fast / 2, ease: easeInOut } }}>
            {set ? (
              <Button type="button" variant="ghost" className="h-11 px-2 text-xs text-muted-foreground hover:text-foreground sm:h-8" disabled={disabled} aria-label={`Clear the ${name} dates`} onClick={clear}>
                <X aria-hidden strokeWidth={1.5} />
                Clear
              </Button>
            ) : <span className="text-xs text-muted-foreground">Does not run</span>}
          </motion.div>
        </AnimatePresence>
      </div>
      <div className="grid gap-4 @4xl:grid-cols-2">
        {([["from", "Starts"], ["to", "Ends"]] as const).map(([k, label]) => {
          const id = `${base}-${k}`;
          const error = errors[`${field}.${k}`];
          return (
            <FormField key={k} id={id} label={label} error={error}>
              <DateTimeField id={id} label={`${name} ${label.toLowerCase()}`} value={value[k]} disabled={disabled} invalid={Boolean(error)} describedBy={error ? `${id}-error` : undefined} onChange={(iso) => onChange({ ...value, [k]: iso })} />
            </FormField>
          );
        })}
      </div>
    </div>
  );
}

const WORDS = {
  words: { id: "season-words", ai: "site.season", icon: Type, title: "Season words", text: "What the top of the home page, the foot of the store and the ribbon say while each look runs. The everyday words come back by themselves." },
  words_women: { id: "season-words-women", ai: "site.season_women", icon: Venus, title: "Season words on the women's side", text: "The same words for the women's pages: the top of their front page, the foot and the ribbon." },
} as const;

/** One side's words of the opening, the closing line and the ribbon while a look runs. */
export function SeasonWordsCard({ side, values, errors, disabled, canEdit, defaults, onChange }: Props & { side: keyof typeof WORDS; defaults?: Season["words"] }) {
  const { id, ai, icon, title, text } = WORDS[side];
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="scroll-mt-20 border border-border bg-background">
      <header className="border-b border-border px-4 py-3 sm:px-5">
        <h2 id={`${id}-title`} className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={icon} />{title}</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">{text}</p>
      </header>
      <div className="grid gap-6 p-4 sm:p-5">
        {side === "words_women" ? <Reveal show={values.men_only} className="-mb-6"><div className="pb-6"><Note>The look is kept off the women&apos;s side now, so these words wait.</Note></div></Reveal> : null}
        {LOOKS.map((l) => (
          <LookWords key={l.id} name={l.name} field={`season.${side}.${l.id}`} ai={ai} values={values[side][l.id]} defaults={defaults?.[l.id]} errors={errors} disabled={disabled} canEdit={canEdit} onChange={(w) => onChange({ ...values, [side]: { ...values[side], [l.id]: w } })} />
        ))}
        <Note>Leave a box empty to use the words shown faintly inside it. Put * on both sides of a word to slant it. On the ribbon, put / between greetings and it tells them in turn.</Note>
      </div>
    </section>
  );
}

type Words = Season["words"][SeasonLook];
type WordsProps = { name: string; field: string; ai: string; values: Words; defaults?: Words; errors: BrandErrors; disabled: boolean; canEdit: boolean; onChange: (next: Words) => void };

function LookWords({ name, field, ai, values, defaults, errors, disabled, canEdit, onChange }: WordsProps) {
  const base = useId();
  const set = (k: keyof Words, v: string) => onChange({ ...values, [k]: v });
  const r = restoreFor(defaults, values, set, { canRestore: canEdit, disabled, blankIsDefault: true });
  const a = aiFor(ai, values, set, { canEdit, disabled });
  const line = (k: "headline" | "line" | "closing", label: string) => {
    const id = `${base}-${k}`;
    const error = errors[`${field}.${k}`];
    return (
      <FormField id={id} restore={r(k)} ai={a(k)} label={label} error={error} hint={<LetterCount n={checkMarkdown(values[k], "line").visible} max={SEASON_MAX[k]} />}>
        <MarkdownEditor kind="line" name={`${name} ${k === "closing" ? "closing line" : k}`} field={fieldProps(id, error, true)} dataField={`${field}.${k}`} value={values[k]} disabled={disabled} placeholder={defaults?.[k]} onChange={(v) => set(k, v)} />
      </FormField>
    );
  };
  const plain = (k: "button" | "ribbon", label: string) => {
    const id = `${base}-${k}`;
    const error = errors[`${field}.${k}`];
    return (
      <FormField id={id} restore={r(k)} ai={a(k)} label={label} error={error} hint={<LetterCount n={[...values[k].trim()].length} max={SEASON_MAX[k]} />}>
        <Input {...fieldProps(id, error, true)} data-site-field={`${field}.${k}`} value={values[k]} disabled={disabled} placeholder={defaults?.[k]} onChange={(e) => set(k, e.target.value)} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
    );
  };
  return (
    <div role="group" aria-labelledby={`${base}-name`} className="grid gap-4 not-first:border-t not-first:border-border not-first:pt-4">
      <p id={`${base}-name`} className="text-[0.65rem] tracking-label text-muted-foreground uppercase">{name}</p>
      {line("headline", "Headline")}
      {line("line", "Line under it")}
      {plain("button", "Button")}
      {line("closing", "Closing line, at the foot of the store")}
      {plain("ribbon", "Ribbon, across the top corner of every page")}
    </div>
  );
}

/** Where the lights show, the piece in the window and midnight. The evening theme waits, with the store's theme switch. */
export function SeasonLightsCard({ values, errors, disabled, canEdit, onChange }: Props) {
  const base = useId();
  const { shut, note } = useSeasonRole(canEdit, disabled);
  return (
    <section id="season-lights" aria-labelledby="season-lights-title" className="scroll-mt-20 border border-border bg-background">
      <header className="border-b border-border px-4 py-3 sm:px-5">
        <h2 id="season-lights-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Lightbulb} />Where the lights show</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">Each place on its own, the piece in the window, and midnight on the last night of the year.</p>
      </header>
      <div className="grid gap-5 p-4 sm:p-5">
        {note ? <Note>{note}</Note> : null}
        <div role="group" aria-label="Places" className="grid divide-y divide-border">
          {PLACES.map((p) => (
            <SwitchRow key={p.key} label={p.label} text={p.text} checked={values.where[p.key]} disabled={shut} onChange={(on) => onChange({ ...values, where: { ...values.where, [p.key]: on } })} />
          ))}
        </div>
        <PiecePick id={`${base}-ledge`} label="Piece in the window" empty="The house hat stands there" hint="A piece needs a see-through photo to stand there. The women's side has no window." field="season.ledge" value={values.ledge} error={errors["season.ledge"]} disabled={shut} onChange={(ledge) => onChange({ ...values, ledge })} />
        <div className="grid gap-3 border-t border-border pt-2">
          <SwitchRow label="Midnight on 31 December" text="For anyone on the home page as the year turns: the lights go out one by one, the ribbon leaves the hat and the New Year lights come up. Later visitors in the dark store see the new lights brighten once." checked={values.midnight.on} disabled={shut} onChange={(on) => onChange({ ...values, midnight: { ...values.midnight, on } })} />
          <Reveal show={values.midnight.on} className="-mx-1 px-1">
            <div className="pb-1">
              <PiecePick id={`${base}-midnight`} label="Piece the New Year button opens" empty="Opens the home page's own link" hint="Make sure it can be bought or reserved by then." field="season.midnight.product" value={values.midnight.product} error={errors["season.midnight.product"]} disabled={shut} onChange={(product) => onChange({ ...values, midnight: { ...values.midnight, product } })} />
            </div>
          </Reveal>
        </div>
      </div>
    </section>
  );
}

function SwitchRow({ label, text, checked, disabled, onChange }: { label: string; text: string; checked: boolean; disabled: boolean; onChange: (on: boolean) => void }) {
  const id = useId();
  return (
    <div className="flex min-h-14 items-center justify-between gap-4 py-2.5">
      <label htmlFor={id} className="grid min-w-0 gap-0.5 text-sm text-foreground">
        {label}
        <span className="text-xs text-pretty text-muted-foreground">{text}</span>
      </label>
      <Switch id={id} checked={checked} disabled={disabled} onCheckedChange={onChange} aria-label={label} />
    </div>
  );
}

type PieceProps = { id: string; label: string; empty: string; hint: string; field: string; value: string; error?: string; disabled: boolean; onChange: (slug: string) => void };

/** A piece from the store, or none for the store's own choice, with a way to open it. */
function PiecePick({ id, label, empty, hint, field, value, error, disabled, onChange }: PieceProps) {
  return (
    <FormField id={id} label={label} error={error} hint={value ? hint : `${empty}. ${hint}`}>
      <StoreLinkField field={fieldProps(id, error, true)} dataField={field} value={value ? PIECE + value : ""} disabled={disabled} products optional onChange={(href) => onChange(slugOf(href))} />
      <Reveal show={value !== ""}>
        <OutLink href={`/products?q=${encodeURIComponent(value)}`}>Open the piece</OutLink>
      </Reveal>
    </FormField>
  );
}
