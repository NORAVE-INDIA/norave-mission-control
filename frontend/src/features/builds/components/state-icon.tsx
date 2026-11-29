"use client";

import { Ban, CircleCheck, CircleDashed, CircleSlash, CircleX } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";

import { cn } from "@/lib/utils";

import { STATE_LABEL, type State } from "../lib/status";

const ICON = { success: CircleCheck, failure: CircleX, queued: CircleDashed, skipped: Ban, cancelled: CircleSlash } as const;
const TONE: Record<State, string> = {
  success: "text-success",
  failure: "text-danger",
  running: "text-foreground",
  queued: "text-muted-foreground",
  skipped: "text-muted-foreground",
  cancelled: "text-muted-foreground",
};

/** The mark for a run, job or step. A running one breathes, so it is seen from across the room. */
export function StateIcon({ state, className }: { state: State; className?: string }) {
  const still = useReducedMotion();
  if (state === "running") {
    return (
      <span role="img" aria-label={STATE_LABEL.running} className={cn("relative inline-flex size-4 shrink-0 items-center justify-center", className)}>
        <motion.span
          aria-hidden
          className="absolute inset-0 rounded-full border border-foreground"
          animate={still ? undefined : { scale: [1, 1.5], opacity: [0.6, 0] }}
          transition={{ duration: 1.4, repeat: Infinity, ease: "easeOut" }}
        />
        <span aria-hidden className="size-2 rounded-full bg-foreground" />
      </span>
    );
  }
  const Icon = ICON[state];
  return <Icon role="img" aria-label={STATE_LABEL[state]} className={cn("size-4 shrink-0", TONE[state], className)} strokeWidth={1.75} />;
}
