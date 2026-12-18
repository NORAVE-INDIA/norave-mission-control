"use client";

import { domAnimation, LazyMotion, m, useReducedMotion } from "motion/react";

import { duration, ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

/**
 * A group that lies tilted back, like cards laid on a table, and stands up once as the page opens. Wrap a whole
 * section (not each item in a long list); `order` staggers sections a little. It never waits for scrolling, so
 * nothing below the fold stays faded (E7b, 18 Dec 2026: a full page view showed most of the dashboard faded).
 */
export function Unfold({ children, className, order = 0 }: { children: React.ReactNode; className?: string; order?: number }) {
  const still = useReducedMotion() ?? false;
  return (
    <LazyMotion features={domAnimation}>
      {/* Clipped sideways only: while tilted back, the projected card is wider than the page and would scroll it. */}
      <div className={cn("overflow-x-clip [perspective:1600px]", className)}>
        <m.div
          className="origin-top"
          initial={still ? { opacity: 0 } : { opacity: 0, rotateX: 8, y: 16 }}
          animate={{ opacity: 1, rotateX: 0, y: 0 }}
          transition={{ duration: duration.slow * 0.7, ease, delay: order * 0.06 }}
        >
          {children}
        </m.div>
      </div>
    </LazyMotion>
  );
}
