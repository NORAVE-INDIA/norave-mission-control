"use client";

import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useEffect, useRef } from "react";

import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { duration, ease } from "@/lib/motion";

type Props = {
  dirty: boolean;
  saving: boolean;
  /** A problem to show beside the buttons, for example "Some fields need a look." */
  problem: string | null;
  onSave: () => void;
  onDiscard: () => void;
  /** Where a click or Back was headed when the question was asked. */
  leaving: string | null;
  onStay: () => void;
  onLeave: () => void;
};

/** Save and Discard for Basics, SEO, Tax and legal and Amazon. It comes up from the bottom of the screen once something is typed and goes away when
 * all is saved (the header says Saved), so it never covers the page for nothing. Also asks before leaving with unsaved changes. */
export function SaveBar({ dirty, saving, problem, onSave, onDiscard, leaving, onStay, onLeave }: Props) {
  const reduce = useReducedMotion();
  const shown = dirty || saving || problem !== null;
  const bar = useRef<HTMLDivElement>(null);
  // The bar leaves once all is saved. If the keyboard was on Save or Discard, it moves to the page's first heading
  // instead of being dropped at the very top.
  useEffect(() => {
    if (shown || !bar.current?.contains(document.activeElement)) return;
    document.querySelector<HTMLElement>("[data-section-heading]")?.focus({ preventScroll: true });
  }, [shown]);
  return (
    <>
      <AnimatePresence initial={false}>
        {shown ? (
      <motion.div key="bar" ref={bar} initial={reduce ? { opacity: 0 } : { y: "100%" }} animate={reduce ? { opacity: 1 } : { y: 0 }} exit={reduce ? { opacity: 0 } : { y: "100%" }} transition={{ duration: duration.menu, ease }} className="sticky bottom-0 z-20 -mx-4 border-t border-border bg-background/95 px-4 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] backdrop-blur-md sm:-mx-6 sm:px-6 lg:-mx-8 lg:px-8">
        <div className="mx-auto flex max-w-7xl flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <p role="status" aria-live="polite" className={problem ? "text-sm text-danger" : "text-sm text-muted-foreground"}>
            {problem ?? (saving ? "Saving" : "You have unsaved changes.")}
          </p>
          <div className="flex gap-2">
            <Button type="button" variant="outline" className="h-11 flex-1 px-4 sm:h-9 sm:flex-none" disabled={!dirty || saving} onClick={onDiscard}>
              Discard
            </Button>
            <Button type="button" className="h-11 flex-1 px-5 sm:h-9 sm:flex-none" disabled={!dirty || saving} onClick={onSave}>
              {saving ? "Saving" : "Save"}
            </Button>
          </div>
        </div>
      </motion.div>
        ) : null}
      </AnimatePresence>
      <ConfirmDialog open={leaving !== null} onOpenChange={(o) => !o && onStay()} title="Leave without saving?" description="You have changes that are not saved. If you leave now they are lost." confirmLabel="Leave" onConfirm={onLeave} destructive />
    </>
  );
}
