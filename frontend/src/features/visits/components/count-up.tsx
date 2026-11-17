"use client";

import { animate, useReducedMotion } from "motion/react";
import { useEffect, useRef } from "react";

import { ease } from "@/lib/motion";

/** A whole number that counts up from nothing when it first shows, then moves to a new value the same way. */
export function CountUp({ value, className }: { value: number; className?: string }) {
  const el = useRef<HTMLSpanElement>(null);
  const from = useRef(0);
  const reduce = useReducedMotion();
  useEffect(() => {
    const node = el.current;
    if (!node) return;
    if (reduce) {
      node.textContent = value.toLocaleString("en-IN");
      from.current = value;
      return;
    }
    const controls = animate(from.current, value, {
      duration: 0.9,
      ease,
      onUpdate: (v) => {
        from.current = v;
        node.textContent = Math.round(v).toLocaleString("en-IN");
      },
    });
    return () => controls.stop();
  }, [value, reduce]);
  return (
    <span ref={el} className={className}>
      {value.toLocaleString("en-IN")}
    </span>
  );
}
