"use client";

import { useMutation } from "@tanstack/react-query";
import { Sparkles } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";

import { answerSchema } from "@/components/shared/ai-words";
import { Button } from "@/components/ui/button";
import { apiSend, errorMessage } from "@/lib/api/client";
import { duration, ease, easeInOut } from "@/lib/motion";

/**
 * Read it for me (E8d): the funnel in two or three plain sentences, written by AI from the numbers on the screen and
 * nothing else. Nothing is kept; other days need a new reading.
 */
export function FunnelReading({ facts }: { facts: string }) {
  const reduce = useReducedMotion();
  const read = useMutation({
    mutationFn: (f: string) => apiSend("POST", "/v1/ai/text", { field: "funnel.read", action: "fill", text: f }, answerSchema, { timeoutMs: 55_000 }),
  });
  // A reading of other days is never shown under these numbers.
  const shown = read.data && read.variables === facts ? read.data : null;
  const failed = read.error && read.variables === facts ? read.error : null;
  return (
    <section aria-labelledby="funnel-reading" className="grid gap-3 border-t border-border pt-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 id="funnel-reading" className="text-xs tracking-label text-muted-foreground uppercase">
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
              {shown.problems.length ? `Check before acting on it: ${shown.problems.join(" ")}` : "Written by AI from the numbers above. Check them before acting on it."}
            </p>
          </motion.div>
        ) : failed ? (
          <motion.p key="failed" role="alert" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} className="text-sm text-danger">
            {errorMessage(failed)}
          </motion.p>
        ) : (
          <motion.p key="ask" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} className="text-sm text-muted-foreground">
            AI can say where people stop and which step is most worth a look, from these numbers only.
          </motion.p>
        )}
      </AnimatePresence>
    </section>
  );
}
