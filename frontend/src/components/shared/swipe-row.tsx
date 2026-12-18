"use client";

import { useEffect, useRef } from "react";
import { useReducedMotion } from "motion/react";

import { cn } from "@/lib/utils";

/** The chosen item inside the row: a pill, a tab or the current section link. */
const ON = '[aria-pressed="true"], [aria-selected="true"], [aria-current]';
/** The faded right edge, so an item under it counts as out of view. */
const FADE = 32;

type SwipeRowProps = {
  /** Changes when the chosen item changes or the items widen (counts arriving); null leaves the row where it is. */
  watch: string | null;
  className?: string;
  children: React.ReactNode;
};

/** A row of pills, tabs or links wider than a phone: it slides sideways inside itself (never the page), the right edge
 * fades so more always shows past it, and the chosen item slides into view when it changes. Wider screens can make it
 * wrap through className (md:flex-wrap md:overflow-visible md:[mask-image:none]). */
export function SwipeRow({ watch, className, children }: SwipeRowProps) {
  const row = useRef<HTMLDivElement>(null);
  const reduce = useReducedMotion();
  const moved = useRef(false);
  useEffect(() => {
    const strip = row.current;
    const on = strip?.querySelector<HTMLElement>(ON);
    if (watch === null || !strip || !on || strip.scrollWidth <= strip.clientWidth) return;
    const s = strip.getBoundingClientRect();
    const o = on.getBoundingClientRect();
    // An item already in full view never moves the row under the finger.
    if (o.left >= s.left && o.right <= s.right - FADE) return;
    // The first slide is instant, so a page opened on a far tab does not drift into place.
    strip.scrollTo({ left: strip.scrollLeft + o.left - s.left - (s.width - o.width) / 2, behavior: reduce || !moved.current ? "auto" : "smooth" });
    moved.current = true;
  }, [watch, reduce]);
  return (
    <div
      ref={row}
      data-swipe-row
      className={cn("relative flex min-w-0 overflow-x-auto overscroll-x-contain pr-8 [mask-image:linear-gradient(to_left,transparent,black_2rem)] [scrollbar-width:none]", className)}
    >
      {children}
    </div>
  );
}
