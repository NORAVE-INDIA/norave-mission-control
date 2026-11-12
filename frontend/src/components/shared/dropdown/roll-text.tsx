"use client";

import { AnimatePresence, domAnimation, LazyMotion, m, useReducedMotion } from "motion/react";

import { duration, ease } from "@/lib/motion";

type RollTextProps = {
  text: string;
  /** 1 rolls the new text up from below, -1 down from above. */
  direction: number;
  /** Roll only when the person picked a new value; other changes swap in place. */
  animate: boolean;
};

const roll = {
  enter: (dir: number) => ({ y: `${100 * dir}%`, opacity: 0 }),
  rest: { y: "0%", opacity: 1 },
  leave: (dir: number) => ({ y: `${-100 * dir}%`, opacity: 0 }),
};

/** The chosen label of a select, rolling like a counter when it changes. */
export function RollText({ text, direction, animate }: RollTextProps) {
  const still = useReducedMotion() ?? false;
  const moving = animate && !still;
  return (
    <LazyMotion features={domAnimation}>
      <span className="grid overflow-hidden">
        <AnimatePresence initial={false} custom={direction}>
          <m.span
            key={text}
            custom={direction}
            variants={roll}
            initial={moving ? "enter" : false}
            animate="rest"
            exit={moving ? "leave" : undefined}
            transition={{ duration: duration.base, ease }}
            className="col-start-1 row-start-1 truncate"
          >
            {text}
          </m.span>
        </AnimatePresence>
      </span>
    </LazyMotion>
  );
}
