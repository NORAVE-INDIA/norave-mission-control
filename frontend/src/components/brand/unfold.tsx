"use client";

import { domAnimation, LazyMotion, m, useReducedMotion, useScroll, useTransform } from "motion/react";
import { useRef } from "react";

import { cn } from "@/lib/utils";

/**
 * A group that lies tilted back, like cards laid on a table, and stands up as it
 * scrolls into view. Wrap a whole section (not each item in a long list).
 */
export function Unfold({ children, className }: { children: React.ReactNode; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const still = useReducedMotion() ?? false;
  const { scrollYProgress } = useScroll({ target: ref, offset: ["start end", "start 65%"] });
  const rotateX = useTransform(scrollYProgress, [0, 1], [16, 0]);
  const y = useTransform(scrollYProgress, [0, 1], [48, 0]);
  const opacity = useTransform(scrollYProgress, [0, 1], [0.35, 1]);
  return (
    <LazyMotion features={domAnimation}>
      {/* Clipped sideways only: while tilted back, the projected card is wider than the page and would scroll it. */}
      <div ref={ref} className={cn("overflow-x-clip [perspective:1600px]", className)}>
        <m.div className="origin-top" style={still ? undefined : { rotateX, y, opacity }}>
          {children}
        </m.div>
      </div>
    </LazyMotion>
  );
}
