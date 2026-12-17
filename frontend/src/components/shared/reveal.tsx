"use client";

import { AnimatePresence, motion, useReducedMotion } from "motion/react";

import { duration, ease, easeInOut } from "@/lib/motion";
import { cn } from "@/lib/utils";

type Props = { show: boolean; children: React.ReactNode; className?: string };

/**
 * A message or block that comes and goes both ways: it opens its height and fades in (ease out), and folds and fades
 * away (ease in and out). Nothing pops. With less motion asked for, it only fades.
 */
export function Reveal({ show, children, className }: Props) {
  const reduce = useReducedMotion();
  const gone = reduce ? { opacity: 0 } : { opacity: 0, height: 0 };
  return (
    <AnimatePresence initial={false}>
      {show ? (
        <motion.div
          key="reveal"
          initial={gone}
          animate={{ opacity: 1, height: "auto", transition: { duration: duration.fast, ease } }}
          exit={{ ...gone, transition: { duration: duration.fast, ease: easeInOut } }}
          className={cn("overflow-hidden", className)}
        >
          {children}
        </motion.div>
      ) : null}
    </AnimatePresence>
  );
}
