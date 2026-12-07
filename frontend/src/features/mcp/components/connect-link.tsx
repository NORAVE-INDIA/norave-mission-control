"use client";

import { Check } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";

import { duration, ease } from "@/lib/motion";

export type LinkState = "idle" | "connecting" | "done";

/** The hairline between the two marks is w-24 (96px); the pulse travels its length. */
const LINE = 96;

/**
 * The app and NORAVÉ joined by a hairline (shape from Supabase's OAuth consent card on 21st.dev, restyled to the
 * house): the line draws as the page opens and a diamond pulse crosses it once; while connecting the pulse keeps
 * crossing; once connected the line turns to ink and a check settles in its middle. Reduced motion shows each state
 * without movement.
 */
export function ConnectLink({ app, state }: { app: string; state: LinkState }) {
  const reduce = useReducedMotion();
  const initial = (app.trim()[0] ?? "?").toUpperCase();
  return (
    <div role="img" aria-label={`${app} connecting to NORAVÉ Mission Control`} className="flex items-center justify-center">
      <motion.span
        initial={reduce ? false : { opacity: 0, scale: 0.95 }}
        animate={{ opacity: 1, scale: 1 }}
        transition={{ duration: duration.base, ease }}
        className="grid size-12 place-items-center border border-border bg-surface font-display text-lg text-foreground"
      >
        {initial}
      </motion.span>

      <span className="relative h-px w-24">
        <motion.span
          initial={reduce ? false : { scaleX: 0 }}
          animate={{ scaleX: 1 }}
          transition={{ duration: duration.slow, ease, delay: 0.12 }}
          className="absolute inset-0 origin-left bg-border"
        />
        <motion.span
          initial={false}
          animate={{ scaleX: state === "done" ? 1 : 0 }}
          transition={{ duration: reduce ? 0 : duration.base, ease }}
          className="absolute inset-0 origin-left bg-foreground"
        />
        {reduce || state === "done" ? null : (
          <motion.span
            key={state}
            aria-hidden
            initial={{ x: 0, opacity: 0 }}
            animate={{ x: LINE - 6, opacity: [0, 1, 1, 0] }}
            transition={
              state === "connecting"
                ? { duration: 0.9, ease: "easeInOut", repeat: Infinity, repeatDelay: 0.15 }
                : { duration: 1.1, ease: "easeInOut", delay: 0.85 }
            }
            className="absolute -top-[3px] left-0 size-1.5"
          >
            {/* The diamond is turned inside, so the slide above runs along the line, not along the turn. */}
            <span className="block size-full rotate-45 bg-foreground" />
          </motion.span>
        )}
        <AnimatePresence>
          {state === "done" ? (
            <motion.span
              key="done"
              initial={reduce ? false : { opacity: 0, scale: 0.9 }}
              animate={{ opacity: 1, scale: 1 }}
              transition={{ duration: duration.base, ease }}
              className="absolute top-1/2 left-1/2 grid size-6 -translate-x-1/2 -translate-y-1/2 place-items-center bg-foreground text-background"
            >
              <Check aria-hidden className="size-3.5" strokeWidth={2} />
            </motion.span>
          ) : null}
        </AnimatePresence>
      </span>

      <motion.span
        initial={reduce ? false : { opacity: 0, scale: 0.95 }}
        animate={{ opacity: 1, scale: 1 }}
        transition={{ duration: duration.base, ease, delay: reduce ? 0 : 0.6 }}
        className="grid size-12 place-items-center border border-foreground bg-foreground"
      >
        <span aria-hidden className="size-3 rotate-45 bg-background" />
      </motion.span>
    </div>
  );
}
