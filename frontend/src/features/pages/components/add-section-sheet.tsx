"use client";

import { DetailSheet } from "@/components/shared/detail-sheet";

import { cannotAdd, kindsFor, type SectionValue } from "../lib/pages-form";
import { SECTION_KINDS, type PageKind, type SectionType } from "../lib/sections";

type Props = { page: PageKind; open: boolean; onOpenChange: (open: boolean) => void; sections: readonly SectionValue[]; onAdd: (type: SectionType) => void };

/** The kinds of section this page can carry, each with one line. A kind it cannot take now says why and cannot be picked. */
export function AddSectionSheet({ page, open, onOpenChange, sections, onAdd }: Props) {
  return (
    <DetailSheet open={open} onOpenChange={onOpenChange} title="Add a section" description="Pick what the new section shows. It goes at the end of the page.">
      <ul className="divide-y divide-border">
        {kindsFor(page, SECTION_KINDS).map((k) => {
          const why = cannotAdd(sections, k.type);
          const Icon = k.icon;
          return (
            <li key={k.type}>
              <button
                type="button"
                disabled={why !== null}
                aria-describedby={`add-${k.type}-note`}
                onClick={() => onAdd(k.type)}
                className="flex min-h-14 w-full items-start gap-3 px-4 py-3 text-left transition-colors [@media(hover:hover)]:enabled:hover:bg-surface enabled:active:bg-surface-strong focus-visible:bg-surface focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50 sm:px-5"
              >
                <Icon aria-hidden strokeWidth={1.5} className="mt-0.5 size-5 shrink-0 text-muted-foreground" />
                <span className="grid min-w-0 gap-0.5">
                  <span className="text-sm font-medium text-foreground">{k.label}</span>
                  <span id={`add-${k.type}-note`} className="text-sm text-pretty text-muted-foreground">
                    {why ?? k.description}
                  </span>
                </span>
              </button>
            </li>
          );
        })}
      </ul>
    </DetailSheet>
  );
}
