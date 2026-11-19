"use client";

import { BookOpen, Boxes, FileText, Images, IndianRupee, Layers, PackageOpen, Scale, Search, ShoppingCart, type LucideIcon } from "lucide-react";

import { cn } from "@/lib/utils";

import { SECTIONS, sectionAnchor, type SectionId } from "../lib/readiness";
import { jumpToSection } from "../lib/use-active-section";

/** One icon per editor section, shown in the section list and on each section's heading. */
export const SECTION_ICONS: Record<SectionId, LucideIcon> = {
  basics: FileText,
  images: Images,
  lookbook: BookOpen,
  variants: Layers,
  prices: IndianRupee,
  stock: Boxes,
  batches: PackageOpen,
  seo: Search,
  legal: Scale,
  amazon: ShoppingCart,
};

function SectionIcon({ id }: { id: SectionId }) {
  const Icon = SECTION_ICONS[id];
  return <Icon aria-hidden className="size-4 shrink-0" strokeWidth={1.5} />;
}

type Props = { active: SectionId };

function go(e: React.MouseEvent, id: SectionId) {
  e.preventDefault();
  jumpToSection(id);
}

/** Phone and tablet: one row of section names that scrolls sideways and stays under the header. */
export function SectionTabs({ active }: Props) {
  return (
    <nav aria-label="Product sections" className="-mx-4 overflow-x-auto px-4 sm:-mx-6 sm:px-6 lg:hidden">
      <ul className="flex w-max gap-1">
        {SECTIONS.map((s) => (
          <li key={s.id}>
            <a
              href={`#${sectionAnchor(s.id)}`}
              aria-current={active === s.id ? "location" : undefined}
              onClick={(e) => go(e, s.id)}
              className={cn("flex h-11 items-center gap-2 border-b-2 px-3 text-sm whitespace-nowrap outline-none focus-visible:ring-2 focus-visible:ring-ring", active === s.id ? "border-foreground font-medium text-foreground" : "border-transparent text-muted-foreground hover:text-foreground")}
            >
              <SectionIcon id={s.id} />
              {s.label}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}

/** Desktop: a list down the left that follows the scroll and marks where you are. */
export function SectionRail({ active }: Props) {
  return (
    <nav aria-label="Product sections" className="hidden lg:sticky lg:top-40 lg:block lg:self-start">
      <ul className="flex flex-col">
        {SECTIONS.map((s) => (
          <li key={s.id}>
            <a
              href={`#${sectionAnchor(s.id)}`}
              aria-current={active === s.id ? "location" : undefined}
              onClick={(e) => go(e, s.id)}
              className={cn("flex h-9 items-center gap-2 border-l-2 px-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring", active === s.id ? "border-foreground font-medium text-foreground" : "border-border text-muted-foreground hover:text-foreground")}
            >
              <SectionIcon id={s.id} />
              {s.label}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}
