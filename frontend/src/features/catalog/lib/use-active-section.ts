"use client";

import { useEffect, useState } from "react";

import { sectionAnchor, SECTIONS, type SectionId } from "./readiness";

/** The section nearest the top of the screen, so the section list can mark it (aria-current). */
export function useActiveSection(): SectionId {
  const [active, setActive] = useState<SectionId>(SECTIONS[0].id);
  useEffect(() => {
    const els = SECTIONS.map((s) => document.getElementById(sectionAnchor(s.id))).filter((e): e is HTMLElement => e !== null);
    if (els.length === 0 || typeof IntersectionObserver === "undefined") return;
    const visible = new Set<string>();
    const obs = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (e.isIntersecting) visible.add(e.target.id);
          else visible.delete(e.target.id);
        }
        const first = SECTIONS.find((s) => visible.has(sectionAnchor(s.id)));
        if (first) setActive(first.id);
      },
      // A section counts once its top is in the upper part of the screen.
      { rootMargin: "-160px 0px -55% 0px" },
    );
    for (const el of els) obs.observe(el);
    return () => obs.disconnect();
  }, []);
  return active;
}

/** Scrolls to a section and moves focus to its heading, gently unless the person asks for less motion. */
export function jumpToSection(id: SectionId) {
  const el = document.getElementById(sectionAnchor(id));
  if (!el) return;
  const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  el.scrollIntoView({ behavior: reduce ? "auto" : "smooth", block: "start" });
  el.querySelector<HTMLElement>("[data-section-heading]")?.focus({ preventScroll: true });
}
