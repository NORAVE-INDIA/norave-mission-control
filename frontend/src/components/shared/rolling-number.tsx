"use client";

import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useState } from "react";

import { duration, ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

/** A whole number that rolls to its new value: up when it grows, down when it shrinks. It does not move when it first shows.
 * The padding with its matching pull back keeps digits that hang below the line whole under a tight line height. */
export function RollingNumber({ value, className }: { value: number; className?: string }) {
  const reduce = useReducedMotion();
  const [seen, setSeen] = useState(value);
  const [up, setUp] = useState(true);
  if (seen !== value) {
    setUp(value > seen);
    setSeen(value);
  }
  const from = up ? "55%" : "-55%";
  const to = up ? "-55%" : "55%";
  return (
    <span className={cn("relative -my-[0.2em] inline-flex overflow-hidden py-[0.2em] tabular-nums", className)}>
      <AnimatePresence mode="popLayout" initial={false}>
        <motion.span key={value} className="inline-block" initial={reduce ? false : { y: from, opacity: 0 }} animate={{ y: 0, opacity: 1 }} exit={reduce ? { opacity: 0 } : { y: to, opacity: 0 }} transition={{ duration: reduce ? 0 : duration.fast, ease }}>
          {value.toLocaleString("en-IN")}
        </motion.span>
      </AnimatePresence>
    </span>
  );
}
