"use client";

import { motion, useReducedMotion } from "motion/react";

import { cn } from "@/lib/utils";

/**
 * Blinking Dot (S10a1-4): the mark for something new. Quiet news is an ink dot; loud news (it waits on us) is the
 * danger colour with a thin ring, so the two differ by more than colour. It breathes softly while blinking (until its
 * person has looked at the list) and stays steady after; reduced motion is always steady. `label` is what a screen
 * reader hears; without one the dot is hidden from it (the tab or row carries the words).
 */
export function BlinkingDot({ loud = false, blinking = false, label, className }: { loud?: boolean; blinking?: boolean; label?: string; className?: string }) {
  const reduce = useReducedMotion();
  const breathe = blinking && !reduce;
  return (
    <motion.span
      role={label ? "img" : undefined}
      aria-label={label || undefined}
      aria-hidden={label ? undefined : true}
      data-blinking={breathe ? "" : undefined}
      className={cn("inline-block size-1.5 shrink-0 rounded-full", loud ? "bg-danger ring-2 ring-danger/30" : "bg-foreground", className)}
      initial={false}
      animate={breathe ? { opacity: [1, 0.3, 1] } : { opacity: 1 }}
      transition={breathe ? { duration: 1.8, repeat: Infinity, ease: "easeInOut" } : { duration: 0.16 }}
    />
  );
}
