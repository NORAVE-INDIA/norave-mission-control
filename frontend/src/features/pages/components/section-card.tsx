"use client";

import { ChevronDown, Eye, EyeOff, X } from "lucide-react";
import { useId, useState } from "react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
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
  /** Open when it was just added, so the person can start writing. */
  startOpen?: boolean;
  onChange: (id: string, patch: Partial<SectionValue>) => void;
  onRemove: (id: string) => void;
};

/** The part of the page's refusals that belong to section number `index`, with the section's prefix removed. */
export function errorsOfSection(errors: PageErrors, index: number): PageErrors {
  const start = `sections.${index}.`;
  return Object.fromEntries(Object.entries(errors).filter(([k]) => k.startsWith(start)).map(([k, v]) => [k.slice(start.length), v]));
}

/** One section of a page: its type, a line of what it holds, Hide and Remove, and its fields when opened. */
export function SectionCard({ section, index, errors, disabled, startOpen = false, onChange, onRemove }: Props) {
  const [open, setOpen] = useState(startOpen);
  const bodyId = useId();
  const own = errorsOfSection(errors, index);
  const failing = Object.keys(own).length > 0;
  // A refusal always shows, so a card with a problem opens itself.
  const shown = open || failing;
  const kind = kindOf(section.type);
  const Icon = kind?.icon;
  const label = sectionLabel(section.type);
  return (
    <div data-section-id={section.id} className={cn("grid min-w-0 gap-3", section.hidden && "opacity-70")}>
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
        {Icon ? <Icon aria-hidden strokeWidth={1.5} className="size-5 shrink-0 text-muted-foreground" /> : null}
        <div className="min-w-0 flex-1 basis-40">
          <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
            {label}
            {section.hidden ? <Badge variant="outline">Hidden</Badge> : null}
            {failing && !shown ? <Badge variant="destructive">Needs a look</Badge> : null}
          </p>
          <p className="truncate text-sm text-muted-foreground">{sectionSummary(section)}</p>
        </div>
        <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" aria-expanded={shown} aria-controls={bodyId} aria-label={`${shown ? "Close" : "Edit"} ${label.toLowerCase()} section ${index + 1}`} onClick={() => setOpen(!shown)}>
          <ChevronDown aria-hidden strokeWidth={1.5} className={cn("transition-transform duration-(--duration-base) ease-(--ease-soft)", shown && "rotate-180")} />
          {shown ? "Close" : "Edit"}
        </Button>
      </div>
      {own.type || own.id ? (
        <p role="alert" className="text-xs text-danger">
          {own.type ?? own.id}
        </p>
      ) : null}
      {shown ? (
        <div id={bodyId} className="grid gap-4 border-t border-border pt-4">
          <SectionFields section={section} errors={own} disabled={disabled} onChange={(patch) => onChange(section.id, patch)} />
          {disabled ? null : (
            <div className="flex flex-wrap gap-2">
              <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" aria-label={`${section.hidden ? "Show" : "Hide"} ${label.toLowerCase()} section ${index + 1}`} onClick={() => onChange(section.id, { hidden: !section.hidden })}>
                {section.hidden ? <Eye aria-hidden strokeWidth={1.5} /> : <EyeOff aria-hidden strokeWidth={1.5} />}
                {section.hidden ? "Show on the store" : "Hide from the store"}
              </Button>
              <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" aria-label={`Remove ${label.toLowerCase()} section ${index + 1}`} onClick={() => onRemove(section.id)}>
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
