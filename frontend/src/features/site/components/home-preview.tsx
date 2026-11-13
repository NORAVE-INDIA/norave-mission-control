import { Markdown, MarkdownLine } from "@/components/shared/markdown";

import { cssPosition } from "../lib/focus";
import type { HomeValues } from "../lib/home-form";
import { useHeroImage } from "./hero-field";

type FrameProps = { values: HomeValues; image: string | null; alt: string; frame: "desktop" | "phone" };

const FRAME = { desktop: "aspect-video w-full", phone: "aspect-[4/5] w-44 sm:w-48" } as const;

/** One cropped frame: the photograph filling it, positioned on the focus point, with the words over it. */
function Frame({ values, image, alt, frame }: FrameProps) {
  const { hero } = values;
  const label = frame === "desktop" ? "Desktop, 16 by 9" : "Phone, 4 by 5";
  return (
    <figure className="grid gap-1.5">
      <div className={`relative overflow-hidden bg-surface-strong ring-1 ring-border ${FRAME[frame]}`} data-frame={frame}>
        {image && hero ? (
          // Served from the media bucket, already resized.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={image} alt={alt} width={1920} height={1080} decoding="async" data-testid={`preview-${frame}`} className="absolute inset-0 size-full object-cover" style={{ objectPosition: cssPosition(hero.x, hero.y) }} />
        ) : null}
        <div className={`absolute inset-0 flex flex-col justify-end gap-1 p-3 ${image && hero ? "bg-gradient-to-t from-photo-shade via-photo-shade/30 to-transparent text-photo-text" : "text-foreground"} ${frame === "desktop" ? "sm:p-5" : ""}`}>
          {values.eyebrow ? (
            <p className="tracking-label text-[0.55rem] uppercase opacity-80 sm:text-[0.62rem]">
              <MarkdownLine text={values.eyebrow} />
            </p>
          ) : null}
          <p className={`font-display leading-tight ${frame === "desktop" ? "text-lg sm:text-2xl" : "text-base"}`}>{values.headline.trim() ? <MarkdownLine text={values.headline} /> : "Your headline"}</p>
          {values.body.trim() ? <Markdown text={values.body} className={`max-h-[4.5lh] overflow-hidden opacity-90 ${frame === "desktop" ? "max-w-md text-xs sm:text-sm" : "text-[0.7rem]"}`} /> : null}
          {values.ctaLabel.trim() ? <span className="mt-1 inline-flex w-fit border border-current px-3 py-1 text-[0.65rem] tracking-wide uppercase">{values.ctaLabel.trim()}</span> : null}
        </div>
      </div>
      <figcaption className="text-xs text-muted-foreground">{label}</figcaption>
    </figure>
  );
}

/** The home page's top as it will look, in a desktop frame and a phone frame. Not the live store. */
export function HomePreview({ values }: { values: HomeValues }) {
  const image = useHeroImage(values.hero);
  return (
    <section aria-label="Preview" className="grid gap-3 border border-border bg-background p-4 sm:p-5">
      <p className="tracking-label text-[0.62rem] uppercase text-muted-foreground">Preview, not the live store</p>
      <Frame values={values} image={image.url} alt={image.alt} frame="desktop" />
      <Frame values={values} image={image.url} alt={image.alt} frame="phone" />
    </section>
  );
}
