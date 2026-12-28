"use client";

import { ImagePlus, X } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { MediaPicker } from "@/components/shared/media-picker";
import { Button } from "@/components/ui/button";
import { useMediaAsset } from "@/features/media/api/hooks";
import { previewUrl } from "@/features/media/lib/variants";

import type { HeroValue } from "../lib/home-form";
import { FocusPad } from "./focus-pad";

/** The picture and words of a hero. Uses what the server sent, and looks the asset up for one just picked. */
export function useHeroImage(hero: HeroValue | null): { url: string | null; alt: string } {
  const lookup = useMediaAsset(hero && !hero.url ? hero.assetId : null);
  if (!hero) return { url: null, alt: "" };
  if (hero.url) return { url: hero.url, alt: hero.alt };
  return { url: lookup.data ? previewUrl(lookup.data) : null, alt: lookup.data?.alt_text ?? "" };
}

/** Words and anchor for a photograph that is not the home hero, such as the photo section of a page. */
export type HeroCopy = { title: string; empty: string; picker: string; domId: string; hint: string };
const HERO_COPY: HeroCopy = { title: "Hero photograph", empty: "No photograph. The home page will show text only.", picker: "Choose the hero photograph", domId: "site-hero", hint: "Click or tap the photograph to say which part must always stay in view. The previews on this page follow it." };

type Props = { hero: HeroValue | null; disabled: boolean; error?: string; onChange: (hero: HeroValue | null) => void; copy?: HeroCopy; /** Show the library's description under the photograph. */ showAlt?: boolean };

/** Choose a photograph from the library, then place the focus point by clicking it or with the steppers. */
export function HeroField({ hero, disabled, error, onChange, copy = HERO_COPY, showAlt = true }: Props) {
  const [picking, setPicking] = useState(false);
  const image = useHeroImage(hero);

  return (
    <div id={copy.domId} tabIndex={-1} className="grid gap-3 outline-none">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-sm font-medium text-foreground">{copy.title}</span>
      </div>
      {hero ? (
        <>
          <FocusPad url={image.url} x={hero.x} y={hero.y} disabled={disabled} hint={copy.hint} onChange={(at) => onChange({ ...hero, ...at })} />
          <div className="grid gap-1">
            {showAlt ? <p className="text-sm text-muted-foreground">{image.alt ? `Alt text: ${image.alt}` : "Alt text comes from the library."}</p> : null}
            <Link href={`/media?asset=${hero.assetId}`} className="inline-flex min-h-8 items-center text-xs text-foreground underline underline-offset-4">
              Edit in Media
            </Link>
          </div>
        </>
      ) : (
        <p className="text-sm text-muted-foreground">{copy.empty}</p>
      )}
      {disabled ? null : (
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => setPicking(true)}>
            <ImagePlus aria-hidden strokeWidth={1.5} />
            {hero ? "Change photograph" : "Choose photograph"}
          </Button>
          {hero ? (
            <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" onClick={() => onChange(null)}>
              <X aria-hidden strokeWidth={1.5} />
              Remove
            </Button>
          ) : null}
        </div>
      )}
      {error ? (
        <p role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : null}
      <MediaPicker open={picking} onOpenChange={setPicking} title={copy.picker} confirmLabel="Use this photograph" exclude={hero ? [hero.assetId] : []} onPick={(ids, alt) => ids[0] && onChange({ assetId: ids[0], x: 50, y: 50, url: "", alt })} />
    </div>
  );
}
