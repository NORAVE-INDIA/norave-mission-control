"use client";

import { domAnimation, type HTMLMotionProps, LazyMotion, m, useReducedMotion } from "motion/react";
import type { ComponentProps } from "react";

import { duration, ease } from "@/lib/motion";

/** Folded flat against the button: from the top edge when it opens below, the bottom edge when above. */
const flat = (side?: string) => (side === "top" ? "inset(100% 0% 0% 0%)" : "inset(0% 0% 100% 0%)");

const variants = {
  folded: (side?: string) => ({ clipPath: flat(side), opacity: 0.4 }),
  open: { clipPath: "inset(0% 0% 0% 0%)", opacity: 1 },
  // fades out, then folds flat while unseen: a select stays in the page, so the next open unfolds again
  gone: (side?: string) => ({
    opacity: 0,
    clipPath: flat(side),
    transition: { opacity: { duration: duration.fast, ease }, clipPath: { delay: duration.fast, duration: 0 } },
  }),
};

type UnfoldProps = HTMLMotionProps<"div"> & { side?: string; open: boolean };

/** A dropdown panel that unfolds away from its button with Motion and fades out on close. */
function Unfold({ side, open, ...props }: UnfoldProps) {
  const still = useReducedMotion() ?? false;
  return (
    <LazyMotion features={domAnimation}>
      <m.div {...props} custom={side} variants={variants} initial="folded" animate={open ? "open" : "gone"} transition={{ duration: still ? 0 : duration.menu, ease }} />
    </LazyMotion>
  );
}

/**
 * Pass as `render` to a Base UI Select or Menu popup: it unfolds when it opens
 * and fades when it closes. Base UI waits for the fade to finish before it
 * removes the popup, so no AnimatePresence is needed.
 */
export function renderUnfold(props: ComponentProps<"div">, state: { side?: string; open: boolean }) {
  return <Unfold {...(props as HTMLMotionProps<"div">)} side={state.side} open={state.open} />;
}
