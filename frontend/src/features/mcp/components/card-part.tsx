"use client";

import { motion, useReducedMotion } from "motion/react";

import { duration, ease } from "@/lib/motion";

/** The card's parts arrive one after another (Motion, 50ms apart); reduced motion fades only. */
export const STAGGER = { show: { transition: { staggerChildren: 0.05, delayChildren: 0.15 } } };

/** One part of a staggered card (the Connect and Approve pages). */
export function Part({ children, className }: { children: React.ReactNode; className?: string }) {
  const reduce = useReducedMotion();
  return (
    <motion.div
      variants={{ hidden: reduce ? { opacity: 0 } : { opacity: 0, y: 8 }, show: { opacity: 1, y: 0, transition: { duration: duration.base, ease } } }}
      className={className}
    >
      {children}
    </motion.div>
  );
}
