"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { Input } from "@/components/ui/input";
import { HeroField, type HeroCopy } from "@/features/site/components/hero-field";
import type { HeroValue } from "@/features/site/lib/home-form";

import { LIMITS } from "../lib/sections";
import type { SectionValue } from "../lib/pages-form";

type Props = { section: SectionValue; errors: { photo?: string; alt?: string }; disabled: boolean; onChange: (patch: Partial<SectionValue>) => void };

const COPY = (id: string): HeroCopy => ({ title: "Photograph", empty: "No photograph yet. Choose one from the library.", picker: "Choose the photograph", domId: `photo-${id}`, hint: "Click or tap the photograph to say which part must always stay in view." });

/** A photograph from the library with its focus point, and what it shows in words for people who cannot see it. */
export function SectionImageField({ section, errors, disabled, onChange }: Props) {
  const altId = useId();
  const hero: HeroValue | null = section.assetId ? { assetId: section.assetId, x: section.x, y: section.y, url: section.image, alt: section.alt } : null;
  return (
    <div className="grid gap-4">
      <HeroField
        hero={hero}
        disabled={disabled}
        error={errors.photo}
        copy={COPY(section.id)}
        showAlt={false}
        onChange={(h) => {
          if (!h) return onChange({ assetId: "", image: "", alt: "", x: 50, y: 50 });
          // Another photograph brings its own words from the library; the last one's never stay on it.
          const alt = h.assetId === section.assetId ? section.alt : h.alt || (section.assetId ? "" : section.alt);
          onChange({ assetId: h.assetId, x: h.x, y: h.y, image: h.url, alt });
        }}
      />
      <FormField id={altId} label="Description of the photograph" error={errors.alt} hint={<>Read out to people who cannot see it, and shown if it does not load. <LetterCount n={[...section.alt.trim()].length} max={LIMITS.alt} /></>}>
        <Input {...fieldProps(altId, errors.alt, true)} value={section.alt} disabled={disabled} onChange={(e) => onChange({ alt: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
    </div>
  );
}
