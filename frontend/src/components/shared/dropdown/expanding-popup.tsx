"use client";

import { Popover } from "@base-ui/react/popover";
import { m, useReducedMotion } from "motion/react";
import { type ReactNode, type RefObject, startTransition, useEffect, useMemo, useRef, useState } from "react";

import { duration, ease } from "@/lib/motion";

const FULL = "inset(0px 0px 0px 0px)";

/** The trigger's box as an inset of the popup's box, so a clip can start as the button. */
function insetOf(pop: DOMRect, trigger: DOMRect): string {
  const t = Math.max(0, trigger.top - pop.top);
  const r = Math.max(0, pop.right - trigger.right);
  const b = Math.max(0, pop.bottom - trigger.bottom);
  const l = Math.max(0, trigger.left - pop.left);
  return `inset(${t}px ${r}px ${b}px ${l}px)`;
}

/** The positioner's side offset that lays the popup over its button, so it grows out of the button and folds back in. */
export const overButton = ({ anchor }: { anchor: { height: number } }) => -anchor.height;

type ExpandingPopupProps = {
  /** The button the popup lies over. Place the positioner on top of it (negative side offset). */
  triggerRef: RefObject<HTMLElement | null>;
  className?: string;
  children: ReactNode;
};

/**
 * A Base UI popover popup that grows out of its own button and folds back into
 * it, with Motion. Render inside `AnimatePresence` with `Popover.Portal keepMounted`
 * so the fold back plays before it unmounts.
 */
export function ExpandingPopup({ triggerRef, className, children }: ExpandingPopupProps) {
  const innerRef = useRef<HTMLDivElement>(null);
  const [from, setFrom] = useState<string | null>(null);
  // the click renders only the shell, which starts growing at once; the contents render
  // right after as interruptible work, so a heavy panel never holds up the first frames
  const [filled, setFilled] = useState(false);
  const still = useReducedMotion() ?? false;

  useEffect(() => {
    startTransition(() => setFilled(true));
  }, []);

  // measure once the positioner has placed the popup (two frames: mount, then position)
  useEffect(() => {
    let second = 0;
    const first = requestAnimationFrame(() => {
      second = requestAnimationFrame(() => {
        const pop = innerRef.current?.parentElement;
        const trigger = triggerRef.current;
        setFrom(pop && trigger ? insetOf(pop.getBoundingClientRect(), trigger.getBoundingClientRect()) : FULL);
      });
    });
    return () => {
      cancelAnimationFrame(first);
      cancelAnimationFrame(second);
    };
  }, [triggerRef]);

  const variants = useMemo(
    () => ({
      measuring: { opacity: 0 },
      open: { opacity: 1, clipPath: [from ?? FULL, FULL] },
      folded: { clipPath: from ?? FULL },
    }),
    [from],
  );
  const transition = { duration: still ? 0 : duration.base, ease, opacity: { duration: 0 } };
  // the contents follow the same labels: they fade in as the panel starts to grow, and out before it folds
  const contents = {
    measuring: { opacity: 0 },
    open: { opacity: 1, transition: { duration: still ? 0 : duration.fast, ease } },
    folded: { opacity: 0, transition: { duration: still ? 0 : duration.fast * 0.6, ease } },
  };

  return (
    <Popover.Popup
      className={className}
      render={
        <m.div
          variants={variants}
          initial="measuring"
          animate={from ? "open" : "measuring"}
          exit="folded"
          transition={transition}
        />
      }
    >
      <m.div ref={innerRef} variants={contents}>
        {filled ? children : null}
      </m.div>
    </Popover.Popup>
  );
}
