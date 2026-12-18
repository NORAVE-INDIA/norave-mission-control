"use client";

import { useMutation } from "@tanstack/react-query";
import { Sparkles } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useId } from "react";

import { answerSchema } from "@/components/shared/ai-words";
import { Button } from "@/components/ui/button";
import { apiSend, errorMessage } from "@/lib/api/client";
import { duration, ease, easeInOut } from "@/lib/motion";

type Props = {
  /** The server's field for this reading, for example "funnel.read". */
  field: string;
  /** What is on the screen, as plain lines; empty while the screen is not ready to be read. */
  facts: string;
  /** What the words are written from, said under them, like "the numbers above". */
  from: string;
  /** What AI can say here, shown before it is asked. */
  intro: string;
};

/**
 * Read it for me (E8d, shared since E8f): what is on a screen in two or three plain sentences, written by AI from it
 * and nothing else. Nothing is kept; other facts need a new reading, and a reading is shown only under its own facts.
 */
export function AiReading({ field, facts, from, intro }: Props) {
  const reduce = useReducedMotion();
  const headingId = useId();
  const read = useMutation({
    mutationFn: (f: string) => apiSend("POST", "/v1/ai/text", { field, action: "fill", text: f }, answerSchema, { timeoutMs: 55_000 }),
  });
  // A reading of other facts is never shown under these.
  const shown = read.data && read.variables === facts ? read.data : null;
  const failed = read.error && read.variables === facts ? read.error : null;
  return (
    <section aria-labelledby={headingId} className="grid gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 id={headingId} className="text-xs tracking-label text-muted-foreground uppercase">
          In plain words
        </h3>
        <Button type="button" variant="outline" className="h-11 gap-2 px-4 sm:h-9" disabled={read.isPending || !facts} onClick={() => read.mutate(facts)}>
          <motion.span
            aria-hidden
            className="inline-flex"
            animate={read.isPending && !reduce ? { rotate: 360 } : { rotate: 0 }}
            transition={read.isPending ? { duration: 0.9, ease: "easeInOut", repeat: Infinity } : { duration: 0 }}
          >
            <Sparkles strokeWidth={1.5} className="size-4" />
          </motion.span>
          {read.isPending ? "Reading" : shown ? "Read it again" : "Read it for me"}
        </Button>
      </div>
      <AnimatePresence mode="wait" initial={false}>
        {shown ? (
          <motion.div
            key={shown.text}
            role="status"
            initial={{ opacity: 0, y: reduce ? 0 : 4 }}
            animate={{ opacity: 1, y: 0, transition: { duration: duration.base, ease } }}
            exit={{ opacity: 0, transition: { duration: duration.fast, ease: easeInOut } }}
            className="grid gap-1"
          >
            <p className="text-sm text-pretty text-foreground">{shown.text}</p>
            <p className="text-xs text-muted-foreground">
              {shown.problems.length ? `Check before acting on it: ${shown.problems.join(" ")}` : `Written by AI from ${from}. Check them before acting on it.`}
            </p>
          </motion.div>
        ) : failed ? (
          <motion.p key="failed" role="alert" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} className="text-sm text-danger">
            {errorMessage(failed)}
          </motion.p>
        ) : (
          <motion.p key="ask" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} className="text-sm text-muted-foreground">
            {intro}
          </motion.p>
        )}
      </AnimatePresence>
    </section>
  );
}
