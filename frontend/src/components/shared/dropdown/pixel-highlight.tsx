"use client";

import { type RefObject, useEffect, useRef } from "react";

import { prefersReducedMotion, springEuler, usePixelCanvas } from "./pixel-canvas";

/** A small pixel check mark, as [x, y] cells of 2 css px. */
const CHECK: readonly (readonly [number, number])[] = [
  [0, 2],
  [1, 3],
  [2, 4],
  [3, 3],
  [4, 2],
  [5, 1],
  [6, 0],
];

type PixelHighlightProps = {
  /** The scrolling element that holds the rows. Rows mark themselves with data-highlighted (and data-selected). */
  scrollerRef: RefObject<HTMLElement | null>;
  /** Draw a pixel check on the row marked data-selected. */
  showCheck?: boolean;
};

/**
 * The highlight shared by every dropdown: a field of faint pixels with a solid
 * pixel bar on the left that springs to whichever row is highlighted, by
 * pointer or keyboard. Place it first inside a `relative` popup; rows sit above it.
 */
export function PixelHighlight({ scrollerRef, showCheck = false }: PixelHighlightProps) {
  const spring = useRef({ position: 0, velocity: 0 });
  const snap = useRef(true);

  const { ref, redraw } = usePixelCanvas(({ clear, dot, clip, palette, delta, rect }) => {
    const scroller = scrollerRef.current;
    clear();
    if (!scroller) return false;
    const box = scroller.getBoundingClientRect();
    clip(box.left - rect.left, box.top - rect.top, box.width, box.height);
    const accent = palette.accent;

    if (showCheck) {
      const selected = scroller.querySelector<HTMLElement>("[data-selected]");
      if (selected) {
        const r = selected.getBoundingClientRect();
        const cy = r.top - rect.top + r.height / 2;
        const cx = r.right - rect.left - 24;
        for (const [x, y] of CHECK) dot(cx + x * 2, cy - 5 + y * 2, accent, 1, 2);
      }
    }

    const item = scroller.querySelector<HTMLElement>("[data-highlighted]");
    if (!item) {
      snap.current = true;
      return false;
    }
    const r = item.getBoundingClientRect();
    const target = r.top - rect.top;
    const left = r.left - rect.left;
    if (snap.current || prefersReducedMotion()) {
      spring.current.position = target;
      spring.current.velocity = 0;
      snap.current = false;
    } else {
      springEuler(spring.current, target, delta, 360, 0.82);
    }
    const top = spring.current.position;
    for (let y = top + 3; y < top + r.height - 2; y += 4) {
      for (let x = left + 3; x < left + r.width - 3; x += 4) dot(x, y, accent, 0.1, 2.2);
    }
    for (let y = top + 8; y < top + r.height - 8; y += 3) dot(left, y, accent, 1, 2.2);
    return Math.abs(target - spring.current.position) > 0.3 || Math.abs(spring.current.velocity) > 1;
  });

  useEffect(() => {
    const scroller = scrollerRef.current;
    if (!scroller) return;
    snap.current = true;
    redraw();
    const mo = new MutationObserver(redraw);
    mo.observe(scroller, { subtree: true, attributes: true, attributeFilter: ["data-highlighted", "data-selected"] });
    scroller.addEventListener("scroll", redraw, { passive: true });
    return () => {
      mo.disconnect();
      scroller.removeEventListener("scroll", redraw);
    };
  }, [scrollerRef, redraw]);

  return <canvas ref={ref} aria-hidden="true" className="pointer-events-none absolute inset-0 block size-full text-foreground [image-rendering:pixelated]" />;
}
