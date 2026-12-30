"use client";

import { Aperture, BookOpen, ChevronRight, DoorOpen, EyeOff, FileText, Footprints, Globe, Menu, Package, Search, Star, Users, Venus, Waves, Pause, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useId } from "react";

import { aiFor } from "@/components/shared/ai-words";
import { ChoiceToggle, type ChoiceOption } from "@/components/shared/choice-toggle";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { RestoreDefault, restoreFor } from "@/components/shared/restore-default";
import { TitleIcon } from "@/components/shared/title-icon";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { NewsPart } from "@/features/news/components/news-bits";

import type { SiteDefaults, Women } from "../api/schemas";
import { PAGE_PLACEHOLDER, type BrandErrors } from "../lib/brand-form";
import { toMenuForm } from "../lib/menu-form";
import { menuWords, WOMEN_MAX, womenMenuErrors, type WomenValues } from "../lib/women-form";
import { MenuFields } from "./menu-fields";
import { PreviewButton } from "./preview-button";
import { Result } from "./seo-fields";

const STATES: ChoiceOption<Women["state"]>[] = [
  { value: "off", label: "Off", icon: EyeOff },
  { value: "team", label: "Team only", icon: Users },
  { value: "everyone", label: "Everyone", icon: Globe },
];

/** What each choice means, said under the switch. */
const SAYS: Record<Women["state"], string> = {
  off: "Nobody sees the women's side, and every piece is in the one shop.",
  team: "Devices marked with the Do not count link see the women's side. Shoppers see the store as it is.",
  everyone: "Every page has a Men and Women switch. The men's shop leaves out women's pieces, and the women's shop leaves out men's.",
};

const WALLS: ChoiceOption<Women["wall"]>[] = [
  { value: "moving", label: "Moving", icon: Waves, description: "The pink and the blue drift and mix behind every page." },
  { value: "still", label: "Still", icon: Pause, description: "The same colours, at rest." },
];

export const WOMEN_REFUSED = "Only owners and admins open or close the women's side, or stop its colours.";

/** Everything on the women's side that is set somewhere else. */
const PLACES: { href: string; icon: LucideIcon; title: string; text: string }[] = [
  { href: "/pages/women", icon: FileText, title: "Women's front page", text: "Its sections, from the opening words to the Journal" },
  { href: "/trending?side=women", icon: Star, title: "Women's trending rail", text: "The pieces on it and their order" },
  { href: "/looks?side=women", icon: Aperture, title: "Women's Lookbook", text: "The looks, their pins and closer photos" },
  { href: "/pages", icon: BookOpen, title: "Women's Journal", text: "Every story says whose Journal it is in" },
  { href: "/pages/home", icon: DoorOpen, title: "The door on the home page", text: "The photo and words that lead across" },
  { href: "/visitors?side=women#visits", icon: Footprints, title: "Visits to the women's side", text: "Who opened it in the last 7 days, and what they did" },
];

type Props = {
  values: WomenValues;
  errors: BrandErrors;
  /** The person may not change anything here, or a save is running. */
  disabled: boolean;
  canEdit: boolean;
  defaults: SiteDefaults["women"];
  onChange: (next: WomenValues) => void;
};

function PlaceLink({ href, icon: Icon, title, text }: (typeof PLACES)[number]) {
  return (
    <li>
      <Link href={href} className="group flex min-h-14 items-center gap-3 px-4 py-2 -outline-offset-2 transition-colors duration-(--duration-fast) hover:bg-surface focus-visible:outline-2 focus-visible:outline-ring sm:px-5">
        <Icon aria-hidden strokeWidth={1.5} className="size-5 shrink-0 text-muted-foreground" />
        <span className="grid min-w-0 flex-1">
          <span className="text-sm font-medium text-foreground">{title}</span>
          <span className="text-xs text-pretty text-muted-foreground">{text}</span>
        </span>
        <ChevronRight aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground transition-transform duration-150 ease-out group-hover:translate-x-0.5" />
      </Link>
    </li>
  );
}

/** Who sees the women's side and whether its colours move, with its Blinking Dot, a preview, and the way to everything else on it. */
export function WomensSideCard({ values, errors, disabled, onChange, pieces, preview }: Props & { pieces: number; preview: Omit<React.ComponentProps<typeof PreviewButton>, "look" | "women" | "phone" | "label" | "icon"> }) {
  const allowed = useSession().can("store.design");
  const shut = disabled || !allowed;
  return (
    <section id="women" aria-labelledby="women-title" className="scroll-mt-20 border border-border bg-background">
      <header className="border-b border-border px-4 py-3 sm:px-5">
        <h2 id="women-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Venus} />Women&apos;s side</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">The women&apos;s store at /women, in its own colours, with its own rail, shop, Lookbook and Journal.</p>
      </header>
      <NewsPart row="women" part="women">
        <div className="grid gap-6 p-4 sm:p-5">
          <div data-site-field="women" tabIndex={-1} className="grid gap-2 outline-none">
            <span className="text-sm font-medium text-foreground">Who sees it</span>
            <ChoiceToggle label="Who sees the women's side" options={STATES} value={values.state} disabled={shut} onChange={(state) => onChange({ ...values, state })} className="grid-cols-1 sm:grid-cols-3" />
            <p className="text-xs text-pretty text-muted-foreground">{SAYS[values.state]} It changes when you publish.</p>
            {errors["women.state"] ? <p className="text-sm text-danger">{errors["women.state"]}</p> : null}
          </div>
          <div className="grid gap-2">
            <span className="text-sm font-medium text-foreground">Its colours</span>
            <ChoiceToggle label="The colours behind the women's side" options={WALLS} value={values.wall} disabled={shut} onChange={(wall) => onChange({ ...values, wall })} className="grid-cols-1 sm:grid-cols-2" />
            <p className="text-xs text-pretty text-muted-foreground">They always rest for people whose device asks for less motion.</p>
            {errors["women.wall"] ? <p className="text-sm text-danger">{errors["women.wall"]}</p> : null}
          </div>
          {allowed ? null : <p className="text-xs text-pretty text-muted-foreground">{WOMEN_REFUSED}</p>}
          {errors.women ? <p role="alert" className="text-sm text-danger">{errors.women}</p> : null}
          <div>
            <PreviewButton {...preview} women label="Preview the women's side" />
          </div>
        </div>
        <ul aria-label="Everything on the women's side" className="divide-y divide-border border-t border-border">
          <PlaceLink href="/products?for=women&status=active" icon={Package} title={`${pieces} ${pieces === 1 ? "piece" : "pieces"} in the women's shop`} text="On the store and made for women or everyone" />
          {PLACES.map((p) => (
            <PlaceLink key={p.href} {...p} />
          ))}
        </ul>
      </NewsPart>
    </section>
  );
}

/** The links across the top of the women's side. */
export function WomenMenuCard({ values, errors, disabled, canEdit, defaults, onChange }: Props) {
  return (
    <section id="women-menu" aria-labelledby="women-menu-title" className="scroll-mt-20 border border-border bg-background">
      <header className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1 border-b border-border px-4 py-3 sm:px-5">
        <div className="min-w-0">
          {/* A menu link that leads nowhere jumps here: the card names the link in its message. */}
          <h2 id="women-menu-title" data-site-field="women.nav" tabIndex={-1} className="flex items-center gap-2 font-display text-lg leading-snug text-foreground outline-none"><TitleIcon icon={Menu} />Women&apos;s menu</h2>
          <p className="mt-0.5 text-sm text-muted-foreground">The links across the top of the women&apos;s pages.</p>
        </div>
        {defaults && canEdit ? <RestoreDefault label="women's menu" restore={{ value: menuWords(defaults.nav), current: menuWords(values.nav), disabled, onRestore: () => onChange({ ...values, nav: toMenuForm(defaults) }) }} /> : null}
      </header>
      <div className="p-4 sm:p-5">
        <MenuFields values={values.nav} errors={womenMenuErrors(errors)} disabled={disabled} onChange={(nav) => onChange({ ...values, nav })} />
      </div>
    </section>
  );
}

/** How the women's front page and shop read in search results and link previews. */
export function WomenSearchCard({ values, errors, disabled, canEdit, defaults, pattern, onChange }: Props & { pattern: string }) {
  const ids = { title: useId(), description: useId() };
  const set = (k: keyof WomenValues, v: string) => onChange({ ...values, [k]: v });
  const r = restoreFor<WomenValues>(defaults && { title: defaults.title, description: defaults.description }, values, set, { canRestore: canEdit, disabled });
  const a = aiFor("site", values, set, { canEdit, disabled });
  const title = values.title.trim() || "Women";
  return (
    <section id="women-search" aria-labelledby="women-search-title" className="scroll-mt-20 border border-border bg-background">
      <header className="border-b border-border px-4 py-3 sm:px-5">
        <h2 id="women-search-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Search} />Women&apos;s search results</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">How the women&apos;s front page and shop show in search engines and when a link is shared.</p>
      </header>
      <div className="grid gap-5 p-4 sm:p-5">
        <FormField id={ids.title} restore={r("title")} label="Title" error={errors["women.title"]} hint={<>The women&apos;s front page&apos;s title in search results and browser tabs. <LetterCount n={[...values.title.trim()].length} max={WOMEN_MAX.title} /></>}>
          <Input {...fieldProps(ids.title, errors["women.title"], true)} value={values.title} disabled={disabled} onChange={(e) => set("title", e.target.value)} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
        <FormField id={ids.description} restore={r("description")} ai={a("description", "site.seo.description")} label="Description" error={errors["women.description"]} hint={<>Shown under the title in search results and link previews. <LetterCount n={[...values.description.trim()].length} max={WOMEN_MAX.description} /></>}>
          <Textarea {...fieldProps(ids.description, errors["women.description"], true)} value={values.description} disabled={disabled} rows={3} onChange={(e) => set("description", e.target.value.replace(/\s*\n\s*/g, " "))} className="min-h-24 text-base sm:text-sm" />
        </FormField>
        <section aria-label="Search results preview" className="grid gap-4 border border-border bg-surface p-4">
          <p className="text-[0.6875rem] tracking-[0.18em] text-muted-foreground uppercase">As a search result, not live</p>
          <Result title={pattern.includes(PAGE_PLACEHOLDER) ? pattern.replace(PAGE_PLACEHOLDER, title) : title} description={values.description.trim()} />
        </section>
      </div>
    </section>
  );
}
