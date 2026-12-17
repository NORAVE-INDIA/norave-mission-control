"use client";

import { motion, useReducedMotion } from "motion/react";
import { BookOpen, Boxes, Coins, FileText, Images, IndianRupee, Layers, ListChecks, PackageOpen, Ruler, Scale, Search, ShoppingCart, type LucideIcon } from "lucide-react";

import { SwipeRow } from "@/components/shared/swipe-row";
import { cn } from "@/lib/utils";

import { type SECTIONS, sectionAnchor, type SectionId } from "../lib/readiness";
import { jumpToSection } from "../lib/use-active-section";

/** One icon per editor section, shown in the section list and on each section's heading. */
export const SECTION_ICONS: Record<SectionId, LucideIcon> = {
  basics: FileText,
  images: Images,
  lookbook: BookOpen,
  variants: Layers,
  prices: IndianRupee,
  costs: Coins,
  stock: Boxes,
  batches: PackageOpen,
  seo: Search,
  story: ListChecks,
  fit: Ruler,
  legal: Scale,
  amazon: ShoppingCart,
};

function SectionIcon({ id }: { id: SectionId }) {
  const Icon = SECTION_ICONS[id];
  return <Icon aria-hidden className="size-4 shrink-0" strokeWidth={1.5} />;
}

/** sections: the ones this person sees (sectionsFor). */
type Props = { active: SectionId; sections: typeof SECTIONS };

function go(e: React.MouseEvent, id: SectionId) {
  e.preventDefault();
  jumpToSection(id);
}

/** The mark on the open section slides to the next one, so the eye follows where the page is. */
function useSlide() {
  const reduce = useReducedMotion();
  return reduce ? { duration: 0 } : ({ type: "spring", duration: 0.28, bounce: 0 } as const);
}

/** Phone and tablet: one row of section names that slides sideways, keeps the open one in view and stays under the header. */
export function SectionTabs({ active, sections }: Props) {
  const slide = useSlide();
  return (
    <nav aria-label="Product sections" className="lg:hidden">
      <SwipeRow watch={active} className="-mx-4 pl-4 sm:-mx-6 sm:pl-6">
      <ul className="flex w-max gap-1">
        {sections.map((s) => (
          <li key={s.id}>
            <a
              href={`#${sectionAnchor(s.id)}`}
              aria-current={active === s.id ? "location" : undefined}
              onClick={(e) => go(e, s.id)}
              className={cn("relative flex h-11 items-center gap-2 border-b-2 border-transparent px-3 text-sm whitespace-nowrap outline-none transition-colors duration-150 focus-visible:ring-2 focus-visible:ring-ring", active === s.id ? "font-medium text-foreground" : "text-muted-foreground hover:text-foreground")}
            >
              {active === s.id ? <motion.span layoutId="section-tabs-on" aria-hidden className="absolute inset-x-0 -bottom-0.5 h-0.5 bg-foreground" transition={slide} /> : null}
              <SectionIcon id={s.id} />
              {s.label}
            </a>
          </li>
        ))}
      </ul>
      </SwipeRow>
    </nav>
  );
}

/** Desktop: a list down the left that follows the scroll and marks where you are. */
export function SectionRail({ active, sections }: Props) {
  const slide = useSlide();
  return (
    <nav aria-label="Product sections" className="hidden lg:sticky lg:top-40 lg:block lg:self-start">
      <ul className="flex flex-col">
        {sections.map((s) => (
          <li key={s.id}>
            <a
              href={`#${sectionAnchor(s.id)}`}
              aria-current={active === s.id ? "location" : undefined}
              onClick={(e) => go(e, s.id)}
              className={cn("relative flex h-9 items-center gap-2 border-l-2 border-border px-3 text-sm outline-none transition-colors duration-150 focus-visible:ring-2 focus-visible:ring-ring", active === s.id ? "font-medium text-foreground" : "text-muted-foreground hover:text-foreground")}
            >
              {active === s.id ? <motion.span layoutId="section-rail-on" aria-hidden className="absolute inset-y-0 -left-0.5 w-0.5 bg-foreground" transition={slide} /> : null}
              <SectionIcon id={s.id} />
              {s.label}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}
