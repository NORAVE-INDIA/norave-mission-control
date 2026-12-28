"use client";

import { createContext, useContext, useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { Reveal } from "@/components/shared/reveal";
import { Input } from "@/components/ui/input";
import { HeroField, useHeroImage, type HeroCopy } from "@/features/site/components/hero-field";
import type { HeroValue } from "@/features/site/lib/home-form";
import { cn } from "@/lib/utils";

import { LIMITS } from "../lib/sections";
import type { SectionValue } from "../lib/pages-form";

/** The page being edited is a Journal story, where the store shows a photograph whole beside its words. */
export const InStory = createContext(false);

type Crop = { label: string; box: string };
/** About the shapes the store cuts a photograph to (store: v2/sections/photo-section.tsx, team-showcase.tsx, women/door.tsx, journal-look.ts). */
const CROPS: Record<"photo" | "person" | "door" | "cover", Crop[]> = {
  photo: [{ label: "On a phone", box: "aspect-[3/5] w-20" }, { label: "On a computer", box: "aspect-[11/5] w-48" }],
  person: [{ label: "On the store", box: "aspect-[15/16] w-28" }],
  door: [{ label: "On a phone", box: "aspect-[4/5] w-24" }, { label: "On a computer", box: "aspect-[5/6] w-32" }],
  cover: [{ label: "On the Journal", box: "aspect-[4/5] w-28" }],
};

/** How the store cuts the photograph, small, following the focus point as it moves. */
function CropPreviews({ url, x, y, crops }: { url: string; x: number; y: number; crops: Crop[] }) {
  return (
    <ul aria-label="How the store shows it" className="flex flex-wrap items-end gap-4">
      {crops.map((c) => (
        <li key={c.label} className="grid gap-1.5">
          {/* Served from the media bucket, already resized. */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={url} alt="" decoding="async" className={cn("bg-surface-strong object-cover ring-1 ring-border transition-[object-position] duration-200 motion-reduce:transition-none", c.box)} style={{ objectPosition: `${x}% ${y}%` }} />
          <span className="text-xs text-muted-foreground">{c.label}</span>
        </li>
      ))}
    </ul>
  );
}

type Props = { /** A Journal story's cover, not a section of the page. */ cover?: boolean; section: SectionValue; errors: { photo?: string; alt?: string }; disabled: boolean; onChange: (patch: Partial<SectionValue>) => void };

const COPY = (id: string): HeroCopy => ({ title: "Photograph", empty: "No photograph yet. Choose one from the library.", picker: "Choose the photograph", domId: `photo-${id}`, hint: "Click or tap the photograph to say which part must always stay in view." });

/** A photograph from the library with its focus point, and what it shows in words for people who cannot see it. */
export function SectionImageField({ section, errors, disabled, onChange, cover = false }: Props) {
  const altId = useId();
  const inStory = useContext(InStory);
  const hero: HeroValue | null = section.assetId ? { assetId: section.assetId, x: section.x, y: section.y, url: section.image, alt: section.alt } : null;
  const { url } = useHeroImage(hero);
  const copy = COPY(section.id);
  const whole = !cover && inStory && section.type === "photo";
  return (
    <div className="grid gap-4">
      <HeroField
        hero={hero}
        disabled={disabled}
        error={errors.photo}
        copy={whole ? { ...copy, hint: "A story shows this photograph whole, beside the words that follow it." } : copy}
        showAlt={false}
        onChange={(h) => {
          if (!h) return onChange({ assetId: "", image: "", alt: "", x: 50, y: 50 });
          // Another photograph brings its own words from the library; the last one's never stay on it.
          const alt = h.assetId === section.assetId ? section.alt : h.alt || (section.assetId ? "" : section.alt);
          onChange({ assetId: h.assetId, x: h.x, y: h.y, image: h.url, alt });
        }}
      />
      <Reveal show={url !== null && !whole} className="-mx-1 px-1 py-1">
        {url ? <CropPreviews url={url} x={section.x} y={section.y} crops={CROPS[cover ? "cover" : section.type === "person" || section.type === "door" ? section.type : "photo"]} /> : null}
      </Reveal>
      <FormField id={altId} label="Description of the photograph" error={errors.alt} hint={<>Read out to people who cannot see it, and shown if it does not load. <LetterCount n={[...section.alt.trim()].length} max={LIMITS.alt} /></>}>
        <Input {...fieldProps(altId, errors.alt, true)} value={section.alt} disabled={disabled} onChange={(e) => onChange({ alt: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
    </div>
  );
}
