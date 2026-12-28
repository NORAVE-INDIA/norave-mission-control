"use client";

import { createContext, useContext, useId } from "react";
import { AlignCenter, AlignLeft, ArrowRight, Hash, LayoutGrid, List } from "lucide-react";
import Link from "next/link";

import { DateField } from "@/components/shared/date-field";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { useSession } from "@/features/auth/components/session-provider";
import { LetterCount } from "@/components/shared/letter-count";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { todayLocal } from "@/lib/datetime-parts";
import { checkMarkdown, type MarkdownKind } from "@/lib/markdown";

import type { PageErrors, SectionValue } from "../lib/pages-form";
import { kindOf, LIMITS } from "../lib/sections";
import { CtaFields } from "./cta-fields";
import { ProductPicker } from "./product-picker";
import { SectionImageField } from "./section-image-field";

/** The page being edited is the women's front page, which fills itself from her own rail and Lookbook. */
export const OnWomensPage = createContext(false);

/** Where a section that fills itself gets its pieces, so the person can change them there. */
const FILLS_FROM: Record<string, { href: string; women?: string; label: string } | undefined> = {
  trending: { href: "/trending", women: "/trending?side=women", label: "Choose and order its pieces in Trending" },
  lookbook: { href: "/looks", women: "/looks?side=women", label: "Set up the looks in Lookbook" },
  tiles: { href: "/collections", label: "Set the category covers in Collections" },
  journal: { href: "/pages", label: "Write the stories in Pages" },
  door: { href: "/pages/women", label: "Build the page it leads to" },
};

type MdProps = { label: string; name: string; kind: MarkdownKind; value: string; max: number; error?: string; rows?: number; disabled: boolean; onChange: (next: string) => void };

/** One Markdown text of a section with its letter count. */
function MdField({ label, name, kind, value, max, error, rows, disabled, onChange }: MdProps) {
  const id = useId();
  const editor = useSession().can("content.edit");
  // AI help (Phase D, De) by the kind of words: a line, a paragraph, or a whole page's body.
  const field = kind === "doc" ? "page.doc" : kind === "line" ? "page.line" : "page.text";
  return (
    <FormField id={id} label={label} error={error} hint={<LetterCount n={checkMarkdown(value, kind).visible} max={max} />} ai={editor ? { field, value, onChange, disabled } : undefined}>
      <MarkdownEditor kind={kind} name={name} field={fieldProps(id, error, true)} value={value} disabled={disabled} rows={rows} onChange={onChange} />
    </FormField>
  );
}

type Props = {
  section: SectionValue;
  /** Refusals for this section only, keyed by the part after "sections.<i>." ("headline", "cta.href"). */
  errors: PageErrors;
  disabled: boolean;
  onChange: (patch: Partial<SectionValue>) => void;
};

/** The day a document was last changed, with a button that sets it to today. */
function UpdatedField({ value, error, disabled, onChange }: { value: string; error?: string; disabled: boolean; onChange: (next: string) => void }) {
  const id = useId();
  return (
    <FormField id={id} label="Last updated" error={error} hint="Shown under the title. Set it to today whenever the words change.">
      <div className="flex flex-wrap items-center gap-2">
        <DateField id={id} label="Last updated" value={value} disabled={disabled} invalid={!!error} onChange={onChange} className="w-48" />
        <Button type="button" variant="outline" size="sm" disabled={disabled} onClick={() => onChange(todayLocal())} className="min-h-11 sm:min-h-8">
          Today
        </Button>
      </div>
    </FormField>
  );
}

/** One person (About page): name, role, a few words and a portrait, in the order a person thinks of them. */
function PersonFields({ section: s, errors: e, disabled, onChange }: Props) {
  return (
    <div className="grid gap-5">
      <MdField label="Name" name="heading" kind="line" value={s.heading} max={LIMITS.personName} error={e.heading} disabled={disabled} onChange={(heading) => onChange({ heading })} />
      <MdField label="Role" name="eyebrow" kind="line" value={s.eyebrow} max={LIMITS.personRole} error={e.eyebrow} disabled={disabled} onChange={(eyebrow) => onChange({ eyebrow })} />
      <MdField label="A few words" name="text" kind="text" value={s.body} max={LIMITS.personWords} error={e.body} rows={4} disabled={disabled} onChange={(body) => onChange({ body })} />
      <SectionImageField section={s} errors={{ photo: e.asset_id ?? e.focus, alt: e.alt }} disabled={disabled} onChange={onChange} />
      <p className="text-sm text-muted-foreground">Without a portrait the store shows the initials of the name.</p>
    </div>
  );
}

/** What the store shows when a products section has no count of its own. Mirrors the store's default. */
const DEFAULT_SHOWN = 8;
const COUNTS = [4, 8, 12, 24];

/** The four usual counts, plus the saved one when it is another (set through the agent tools, say). */
function countOptions(count: number) {
  const all = count > 0 && !COUNTS.includes(count) ? [...COUNTS, count].sort((a, b) => a - b) : COUNTS;
  return all.map((n) => ({ value: String(n), label: String(n), icon: Hash }));
}

/** Plain words on a link or button, like a button's text: never Markdown. Empty leaves the placeholder's words to the store. */
function WordsField({ label, placeholder, value, error, disabled, onChange, max = LIMITS.ctaLabel }: { label: string; placeholder: string; value: string; error?: string; disabled: boolean; onChange: (next: string) => void; max?: number }) {
  const id = useId();
  return (
    <FormField id={id} label={label} error={error} hint={<LetterCount n={[...value].length} max={max} />}>
      <Input {...fieldProps(id, error, true)} value={value} placeholder={placeholder} disabled={disabled} onChange={(e) => onChange(e.target.value)} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
    </FormField>
  );
}

/** The fields of one section, by its type. A type with no fields says so. */
export function SectionFields({ section: s, errors: e, disabled, onChange }: Props) {
  const kind = kindOf(s.type);
  const hatId = useId();
  const offersId = useId();
  const women = useContext(OnWomensPage);
  if (!kind) return <p className="text-sm text-muted-foreground">This kind of section is not available here.</p>;
  if (s.type === "person") return <PersonFields section={s} errors={e} disabled={disabled} onChange={onChange} />;
  const has = (f: (typeof kind.fields)[number]) => kind.fields.includes(f);
  const fills = FILLS_FROM[s.type];
  return (
    <div className="grid gap-5">
      {kind.fields.length === 0 ? <p className="text-sm text-muted-foreground">Nothing to write here. It fills itself from the store.</p> : null}
      {fills ? (
        <Link href={(women && fills.women) || fills.href} className="inline-flex min-h-11 items-center gap-1.5 justify-self-start text-sm text-foreground underline-offset-4 outline-none hover:underline focus-visible:underline sm:min-h-9">
          {fills.label}
          <ArrowRight aria-hidden strokeWidth={1.5} className="size-3.5" />
        </Link>
      ) : null}
      {has("eyebrow") ? <MdField label="Eyebrow" name="eyebrow" kind="line" value={s.eyebrow} max={LIMITS.eyebrow} error={e.eyebrow} disabled={disabled} onChange={(eyebrow) => onChange({ eyebrow })} /> : null}
      {has("headline") ? <MdField label="Headline" name="headline" kind="line" value={s.headline} max={LIMITS.headline} error={e.headline} disabled={disabled} onChange={(headline) => onChange({ headline })} /> : null}
      {has("heading") ? <MdField label={s.type === "document" ? "Title" : "Heading"} name="heading" kind="line" value={s.heading} max={s.type === "lookbook" ? LIMITS.lookbookHeading : LIMITS.sectionHeading} error={e.heading} disabled={disabled} onChange={(heading) => onChange({ heading })} /> : null}
      {has("updated") ? <UpdatedField value={s.updated} error={e.updated} disabled={disabled} onChange={(updated) => onChange({ updated })} /> : null}
      {has("body") && s.type === "document" ? (
        <div className="grid gap-1.5">
          <MdField label="Text" name="text" kind="doc" value={s.body} max={LIMITS.docBody} error={e.body} rows={18} disabled={disabled} onChange={(body) => onChange({ body })} />
          <p className="text-xs text-muted-foreground">Start each part with ## and its name, and a smaller part with ###. The store lists the parts at the top so people can jump to them.</p>
        </div>
      ) : has("body") ? (
        <MdField label={s.type === "hero" ? "Body" : s.type === "signup" ? "How the details are used" : "Text"} name="text" kind="text" value={s.body} max={s.type === "hero" ? LIMITS.heroBody : s.type === "signup" ? LIMITS.signupWords : LIMITS.textBody} error={e.body} rows={s.type === "hero" ? 4 : 6} disabled={disabled} onChange={(body) => onChange({ body })} />
      ) : null}
      {has("cta") ? <CtaFields label={s.ctaLabel} href={s.ctaHref} errors={{ label: e["cta.label"], href: e["cta.href"], both: e.cta }} disabled={disabled} onChange={onChange} /> : null}
      {has("product_slug") ? <ProductPicker value={s.productSlug} error={e.product_slug} disabled={disabled} onChange={(productSlug) => onChange({ productSlug })} /> : null}
      {has("photo") ? <SectionImageField section={s} errors={{ photo: e.asset_id ?? e.focus, alt: e.alt }} disabled={disabled} onChange={onChange} /> : null}
      {has("caption") ? <MdField label="Caption" name="caption" kind="line" value={s.caption} max={LIMITS.caption} error={e.caption} disabled={disabled} onChange={(caption) => onChange({ caption })} /> : null}
      {has("align") ? (
        <div className="grid gap-1.5">
          <span className="text-sm font-medium text-foreground">Alignment</span>
          <ChoiceToggle label="Alignment of the text" value={s.align} disabled={disabled} options={[{ value: "left", label: "Left", icon: AlignLeft }, { value: "center", label: "Centre", icon: AlignCenter }]} onChange={(align) => onChange({ align })} />
          {e.align ? <p role="alert" className="text-xs text-danger">{e.align}</p> : null}
        </div>
      ) : null}
      {has("layout") && !women ? (
        <div className="grid gap-1.5">
          <span className="text-sm font-medium text-foreground">Layout</span>
          <ChoiceToggle label="How the products are shown" value={s.layout} disabled={disabled} options={[{ value: "grid", label: "Grid", icon: LayoutGrid }, { value: "list", label: "List", icon: List }]} onChange={(layout) => onChange({ layout })} />
          {e.layout ? <p role="alert" className="text-xs text-danger">{e.layout}</p> : null}
        </div>
      ) : null}
      {has("count") ? (
        <div className="grid gap-1.5">
          <span className="text-sm font-medium text-foreground">Pieces shown</span>
          <ChoiceToggle label="How many pieces are shown" value={String(s.count || DEFAULT_SHOWN)} disabled={disabled} options={countOptions(s.count)} className="grid-cols-4" onChange={(n) => onChange({ count: Number(n) })} />
          <p className="text-xs text-muted-foreground">The rest are on the shop page, behind the link below.</p>
          {e.count ? <p role="alert" className="text-xs text-danger">{e.count}</p> : null}
        </div>
      ) : null}
      {has("view_all") ? <WordsField label={s.type === "journal" ? "Link to the Journal" : "Link to the shop page"} placeholder={s.type === "tiles" ? "Shop all" : s.type === "journal" ? "Read every story" : women ? "Shop every piece" : "View all"} value={s.viewAll} error={e.view_all} disabled={disabled} onChange={(viewAll) => onChange({ viewAll })} /> : null}
      {has("button_label") ? (
        <WordsField label="Button text" placeholder={s.type === "signup" ? "Notify me" : s.type === "door" ? "Shop women" : "View the piece"} value={s.buttonLabel} error={e.button_label} disabled={disabled} onChange={(buttonLabel) => onChange({ buttonLabel })} />
      ) : null}
      {s.type === "signup" ? <p className="text-xs text-muted-foreground">Left empty, the store uses its own words about every new batch, so the line on how the details are used is always there.</p> : null}
      {has("offers") ? (
        <div className="grid gap-3">
          <div className="flex items-center gap-2">
            <Switch id={offersId} checked={s.offers} disabled={disabled} onCheckedChange={(offers) => onChange({ offers })} />
            <label htmlFor={offersId} className="text-sm text-foreground">
              Also ask for offers and news
            </label>
          </div>
          {s.offers ? (
            <>
              <WordsField label="Words beside the box" placeholder="Also send me offers and news" value={s.offersLabel} error={e.offers_label} disabled={disabled} max={LIMITS.offersBox} onChange={(offersLabel) => onChange({ offersLabel })} />
              <p className="text-xs text-muted-foreground">The box is never ticked for the shopper. A tick shows in the person&apos;s choices in People, and they can get campaign emails.</p>
            </>
          ) : null}
        </div>
      ) : null}
      {has("hat") ? (
        <div className="flex items-center gap-2">
          <Switch id={hatId} checked={s.hat} disabled={disabled} onCheckedChange={(hat) => onChange({ hat })} />
          <label htmlFor={hatId} className="text-sm text-foreground">
            Show the house hat beside the words
          </label>
        </div>
      ) : null}
    </div>
  );
}
