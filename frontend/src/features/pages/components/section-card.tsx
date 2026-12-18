"use client";

import { ChevronDown, Eye, EyeOff, GalleryHorizontal, X } from "lucide-react";
import { AnimatePresence, m, LazyMotion, domAnimation, useReducedMotion } from "motion/react";
import { useId, useState } from "react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useLinkTargets } from "@/features/site/api/hooks";
import { duration, ease, easeInOut } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { sectionSummary, type PageErrors, type SectionValue } from "../lib/pages-form";
import { kindOf, sectionLabel } from "../lib/sections";
import { SectionFields } from "./section-fields";

type Props = {
  section: SectionValue;
  index: number;
  /** The refusals of the whole page. The card takes its own by the "sections.<index>." start. */
  errors: PageErrors;
  disabled: boolean;
  /** A save is on its way, so the fields wait. */
  pending?: boolean;
  /** Open when it was just added, so the person can start writing. */
  startOpen?: boolean;
  /** It plays in the new store's story reel at the top of the home page (19d3). */
  inReel?: boolean;
  onChange: (id: string, patch: Partial<SectionValue>) => void;
  onRemove: (id: string) => void;
};

/** The part of the page's refusals that belong to section number `index`, with the section's prefix removed. */
export function errorsOfSection(errors: PageErrors, index: number): PageErrors {
  const start = `sections.${index}.`;
  return Object.fromEntries(Object.entries(errors).filter(([k]) => k.startsWith(start)).map(([k, v]) => [k.slice(start.length), v]));
}

/**
 * The section's picture and line: the product of a featured section by its photo and name (never its address), the
 * photograph of a photo or person section, else the type's icon with its summary.
 */
function useLook(section: SectionValue): { thumb: string; line: string } {
  const featured = section.type === "featured" && section.productSlug !== "";
  const links = useLinkTargets(featured);
  if (!featured) return { thumb: section.image, line: sectionSummary(section) };
  const t = links.data?.items.find((x) => x.href === `/products/${section.productSlug}`);
  return { thumb: t?.thumb_url ?? "", line: t ? t.label : links.isPending ? "Loading the product" : "A product not on the store now" };
}

/** One section of a page: its picture, type, a line of what it holds, Hide and Remove, and its fields when opened. */
export function SectionCard({ section, index, errors, disabled, pending = false, startOpen = false, inReel = false, onChange, onRemove }: Props) {
  // disabled is a role that only looks: it opens a section to read it.
  const open_ = disabled ? "View" : "Edit";
  const [open, setOpen] = useState(startOpen);
  const bodyId = useId();
  const own = errorsOfSection(errors, index);
  const failing = Object.keys(own).length > 0;
  // A refusal always shows, so a card with a problem opens itself.
  const shown = open || failing;
  const still = useReducedMotion() ?? false;
  const kind = kindOf(section.type);
  const Icon = kind?.icon;
  const label = sectionLabel(section.type);
  const look = useLook(section);
  return (
    <div data-section-id={section.id} className="grid min-w-0 gap-3">
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
        <div className={cn("flex min-w-0 flex-1 basis-40 items-center gap-3", section.hidden && "opacity-70")}>
          <span aria-hidden className="flex size-10 shrink-0 items-center justify-center overflow-hidden bg-surface-strong ring-1 ring-border">
            {look.thumb ? (
              // Served from the media bucket, already resized.
              // eslint-disable-next-line @next/next/no-img-element
              <img src={look.thumb} alt="" width={40} height={40} loading="lazy" decoding="async" className="size-full object-cover" />
            ) : Icon ? (
              <Icon strokeWidth={1.5} className="size-4 text-muted-foreground" />
            ) : null}
          </span>
          <div className="min-w-0 flex-1">
            <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
              {label}
              {section.hidden ? <Badge variant="outline">Hidden</Badge> : null}
              {failing && !shown ? <Badge variant="destructive">Needs a look</Badge> : null}
            </p>
            <p className="truncate text-sm text-muted-foreground">{look.line}</p>
            <LazyMotion features={domAnimation}>
              <AnimatePresence initial={false}>
                {inReel ? (
                  <m.p
                    key="reel"
                    className="flex items-start gap-1.5 overflow-hidden text-xs text-muted-foreground"
                    initial={{ opacity: 0, height: 0 }}
                    animate={{ opacity: 1, height: "auto", transition: { duration: still ? 0 : duration.menu, ease } }}
                    exit={{ opacity: 0, height: 0, transition: { duration: still ? 0 : duration.menu * 0.7, ease: easeInOut } }}
                  >
                    <GalleryHorizontal aria-hidden strokeWidth={1.5} className="mt-px size-3.5 shrink-0" />
                    These play as one story reel in the new store
                  </m.p>
                ) : null}
              </AnimatePresence>
            </LazyMotion>
          </div>
        </div>
        {failing ? null : (
          <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" aria-expanded={shown} aria-controls={bodyId} aria-label={`${shown ? "Close" : open_} ${label.toLowerCase()} section ${index + 1}`} onClick={() => setOpen(!shown)}>
            <LazyMotion features={domAnimation}>
              <m.span aria-hidden className="inline-flex" initial={false} animate={{ rotate: shown ? 180 : 0 }} transition={{ duration: still ? 0 : duration.menu, ease }}>
                <ChevronDown strokeWidth={1.5} />
              </m.span>
            </LazyMotion>
            {shown ? "Close" : open_}
          </Button>
        )}
      </div>
      {own.type || own.id ? (
        <p role="alert" className="text-xs text-danger">
          {own.type ?? own.id}
        </p>
      ) : null}
      {shown ? (
        <div id={bodyId} className="grid gap-4 border-t border-border pt-4">
          <SectionFields section={section} errors={own} disabled={disabled || pending} onChange={(patch) => onChange(section.id, patch)} />
          {disabled ? null : (
            <div className="flex flex-wrap gap-2">
              <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={pending} aria-label={`${section.hidden ? "Show" : "Hide"} ${label.toLowerCase()} section ${index + 1}`} onClick={() => onChange(section.id, { hidden: !section.hidden })}>
                {section.hidden ? <Eye aria-hidden strokeWidth={1.5} /> : <EyeOff aria-hidden strokeWidth={1.5} />}
                {section.hidden ? "Show on the store" : "Hide from the store"}
              </Button>
              <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" disabled={pending} aria-label={`Remove ${label.toLowerCase()} section ${index + 1}`} onClick={() => onRemove(section.id)}>
                <X aria-hidden strokeWidth={1.5} />
                Remove
              </Button>
            </div>
          )}
        </div>
      ) : null}
    </div>
  );
}
