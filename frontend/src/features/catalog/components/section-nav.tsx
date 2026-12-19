"use client";

import { motion, useReducedMotion } from "motion/react";
import { useState } from "react";
import { BookOpen, Boxes, Check, ChevronDown, Coins, FileText, Images, IndianRupee, Layers, ListChecks, PackageOpen, Ruler, Scale, Search, Shirt, ShoppingCart, type LucideIcon } from "lucide-react";

import { QuickEdit } from "@/components/shared/quick-edit";
import { duration, ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { groupOf, grouped, type GroupId, type SECTIONS, sectionAnchor, type SectionId } from "../lib/readiness";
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
  pairs: Shirt,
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

/** A heading's name above its sections; a heading holding one section is named by that section alone. */
function GroupLabel({ label, className }: { label: string; className?: string }) {
  return <p className={cn("tracking-label text-[0.65rem] uppercase text-muted-foreground", className)}>{label}</p>;
}

/** The heading over a run of sections on the page itself, a label with a rule (house style). */
export function GroupHeading({ group, sections }: { group: GroupId; sections: typeof SECTIONS }) {
  const g = grouped(sections).find((x) => x.id === group);
  if (!g) return null;
  return (
    <div className="-mb-2 flex items-center gap-3 pt-2">
      {/* One section is named by its own heading, so only the rule marks where the run starts. */}
      {g.sections.length > 1 ? <GroupLabel label={g.label} className="shrink-0" /> : null}
      <span aria-hidden className="h-px flex-1 bg-border" />
    </div>
  );
}

/**
 * Phone and tablet: one button under the header that names the heading and section you are in, and opens every
 * section under its heading. It never slides sideways.
 */
export function SectionMenu({ active, sections }: Props) {
  const [open, setOpen] = useState(false);
  const reduce = useReducedMotion();
  const label = sections.find((s) => s.id === active)?.label ?? sections[0]?.label;
  const group = groupOf(active);
  return (
    <nav aria-label="Product sections" className="lg:hidden">
      <QuickEdit
        open={open}
        onOpenChange={setOpen}
        title="Sections"
        trigger={
          <button type="button" className="-mx-1 flex h-11 w-[calc(100%+0.5rem)] items-center gap-2 px-1 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring">
            <motion.span key={active} initial={reduce ? false : { opacity: 0, y: 3 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: duration.fast, ease }} className="flex min-w-0 flex-1 items-center gap-2">
              <SectionIcon id={active} />
              <span className="truncate">
                {group.label !== label ? <><span className="text-muted-foreground">{group.label},</span>{" "}</> : null}
                <span className="font-medium text-foreground">{label}</span>
              </span>
            </motion.span>
            <ChevronDown aria-hidden strokeWidth={1.5} className={cn("size-4 shrink-0 text-muted-foreground transition-transform duration-200", open && "rotate-180")} />
          </button>
        }
      >
        <div className="-mx-4 -my-2 grid">
          {grouped(sections).map((g) => (
            <div key={g.id} className="py-2">
              {g.sections.length > 1 ? <GroupLabel label={g.label} className="px-4 pb-1" /> : null}
              <ul>
                {g.sections.map((s) => (
                  <li key={s.id}>
                    <a
                      href={`#${sectionAnchor(s.id)}`}
                      aria-current={active === s.id ? "location" : undefined}
                      onClick={(e) => {
                        setOpen(false);
                        go(e, s.id);
                      }}
                      className={cn("flex min-h-11 items-center gap-2 px-4 text-sm outline-none transition-colors duration-150 hover:bg-surface focus-visible:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset", active === s.id ? "font-medium text-foreground" : "text-muted-foreground")}
                    >
                      <SectionIcon id={s.id} />
                      <span className="flex-1">{s.label}</span>
                      <Check aria-hidden strokeWidth={1.5} className={cn("size-4 shrink-0 transition-[opacity,transform] duration-150", active === s.id ? "scale-100 opacity-100" : "scale-75 opacity-0")} />
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      </QuickEdit>
    </nav>
  );
}

/** Desktop: the sections down the left under their headings, following the scroll and marking where you are. */
export function SectionRail({ active, sections }: Props) {
  const slide = useSlide();
  return (
    <nav aria-label="Product sections" className="hidden lg:sticky lg:top-40 lg:block lg:max-h-[calc(100dvh-11rem)] lg:self-start lg:overflow-y-auto lg:overscroll-contain">
      {grouped(sections).map((g) => (
        <div key={g.id} className="pb-3">
          {g.sections.length > 1 ? <GroupLabel label={g.label} className="pb-1 pl-3.5" /> : null}
          <ul className="flex flex-col">
            {g.sections.map((s) => (
              <li key={s.id}>
                <a
                  href={`#${sectionAnchor(s.id)}`}
                  aria-current={active === s.id ? "location" : undefined}
                  onClick={(e) => go(e, s.id)}
                  className={cn("relative flex min-h-8 items-center gap-2 border-l-2 py-1 border-border px-3 text-sm outline-none transition-colors duration-150 focus-visible:ring-2 focus-visible:ring-ring", active === s.id ? "font-medium text-foreground" : "text-muted-foreground hover:text-foreground")}
                >
                  {active === s.id ? <motion.span layoutId="section-rail-on" aria-hidden className="absolute inset-y-0 -left-0.5 w-0.5 bg-foreground" transition={slide} /> : null}
                  <SectionIcon id={s.id} />
                  {s.label}
                </a>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </nav>
  );
}
