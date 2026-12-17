"use client";

import { useEffect, useState } from "react";

import type { ReadinessItem } from "../api/schemas";
import { itemAnchor, sectionAnchor, SECTIONS, type SectionId } from "./readiness";

/** The section nearest the top of the screen, so the section list can mark it (aria-current). */
export function useActiveSection(): SectionId {
  const [active, setActive] = useState<SectionId>(SECTIONS[0].id);
  useEffect(() => {
    const els = SECTIONS.map((s) => document.getElementById(sectionAnchor(s.id))).filter((e): e is HTMLElement => e !== null);
    if (els.length === 0 || typeof IntersectionObserver === "undefined") return;
    const visible = new Set<string>();
    const pick = () => {
      // At the very bottom the last sections can never reach the upper part, so the last one in view wins.
      if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4) {
        const last = els.findLast((e) => e.getBoundingClientRect().top < window.innerHeight);
        const hit = last && SECTIONS.find((s) => sectionAnchor(s.id) === last.id);
        if (hit) return setActive(hit.id);
      }
      const first = SECTIONS.find((s) => visible.has(sectionAnchor(s.id)));
      if (first) setActive(first.id);
    };
    const obs = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (e.isIntersecting) visible.add(e.target.id);
          else visible.delete(e.target.id);
        }
        pick();
      },
      // A section counts once its top is in the upper part of the screen.
      { rootMargin: "-160px 0px -55% 0px" },
    );
    for (const el of els) obs.observe(el);
    window.addEventListener("scrollend", pick);
    return () => {
      obs.disconnect();
      window.removeEventListener("scrollend", pick);
    };
  }, []);
  return active;
}

/** Scrolls to a section and moves focus to its heading, gently unless the person asks for less motion. */
export function jumpToSection(id: SectionId) {
  jumpTo(sectionAnchor(id));
}

/** Scrolls to where a readiness item is fixed: its section, or a panel such as Where it shows. */
export function jumpToItem(item: Pick<ReadinessItem, "code" | "section">) {
  jumpTo(itemAnchor(item));
}

/** Where the bars that stay stuck at the top end once stuck; their height changes as their words wrap on a phone. */
function stuckBottom(): number {
  let bottom = 0;
  for (const bar of document.querySelectorAll<HTMLElement>("[data-sticky-top]")) {
    const css = getComputedStyle(bar);
    if (css.position === "sticky" || css.position === "fixed") bottom = Math.max(bottom, (parseFloat(css.top) || 0) + bar.offsetHeight);
  }
  return bottom;
}

function jumpTo(anchor: string) {
  const el = document.getElementById(anchor);
  if (!el) return;
  const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  // Lands just below the stuck bars, so the heading is never under them.
  window.scrollTo({ top: el.getBoundingClientRect().top + window.scrollY - stuckBottom() - 12, behavior: reduce ? "auto" : "smooth" });
  el.querySelector<HTMLElement>("[data-section-heading]")?.focus({ preventScroll: true });
}
