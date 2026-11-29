"use client";

import { animate, createScope, onScroll, stagger } from "animejs";
import { useEffect, useRef } from "react";

import { cn } from "@/lib/utils";

/** One slice of a sculpture: its height (0 bottom, 1 top) and its half width (0 to 1). */
type Slice = { h: number; r: number };
/** oval: how much longer front to back than side to side (1 is round). tall: how much taller than wide. */
type Shape = { round: boolean; oval: number; tall: number; slices: Slice[]; stitch: { h: number; r: number; count: number } };

/** A western hat: a brim that lifts at the edge, a tall crown, a pinched top. */
function hat(): Shape {
  const slices: Slice[] = [];
  for (let i = 0; i <= 8; i++) {
    const r = 0.56 + (i / 8) * 0.44;
    slices.push({ h: 0.08 + (r - 0.56) * (r - 0.56) * 0.9, r });
  }
  for (let i = 0; i <= 20; i++) {
    const t = i / 20;
    slices.push({ h: 0.12 + t * 0.5, r: 0.5 - t * 0.08 });
  }
  for (let i = 1; i <= 4; i++) slices.push({ h: 0.62 + i * 0.012, r: 0.42 - i * 0.07 });
  return { round: true, oval: 1.32, tall: 1, slices, stitch: { h: 0.17, r: 0.5, count: 28 } };
}

/** The NORAVE diamond: two square pyramids, the upper one shorter like a cut stone. */
function diamond(): Shape {
  const slices: Slice[] = [];
  for (let i = 0; i <= 26; i++) {
    const h = i / 26;
    slices.push({ h, r: h < 0.62 ? h / 0.62 : (1 - h) / 0.38 });
  }
  return { round: false, oval: 1, tall: 1.9, slices: slices.filter((s) => s.r > 0.02).map((s) => ({ ...s, r: s.r * 0.7 })), stitch: { h: 0.62, r: 0.69, count: 24 } };
}

// The sculptures. Add a new one here (a boot, a buckle) and it works everywhere.
const SHAPES = { hat: hat(), diamond: diamond() } as const;

type Props = {
  shape: keyof typeof SHAPES;
  /** Size, for example "size-72 md:size-[28rem]". */
  className?: string;
  /** Scroll opens the slices apart and tips the sculpture. Off where the page does not scroll. */
  scroll?: boolean;
};

/**
 * A NORAVE object drawn in 3D from thin stacked slices, like a contour model,
 * with a ring of saddle stitches. It turns slowly; on scroll the slices open
 * apart and the object tips towards you. Still for people who ask for less motion.
 */
export function Sculpture({ shape, className, scroll = true }: Props) {
  const ref = useRef<HTMLDivElement>(null);
  const s = SHAPES[shape];

  useEffect(() => {
    const root = ref.current;
    if (!root || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const scope = createScope({ root }).add(() => {
      animate(".sculpt-spin", { rotateY: "1turn", duration: 30000, ease: "linear", loop: true });
      animate(".slice", { opacity: [0, 1], delay: stagger(26), duration: 1100, ease: "outQuart" });
      animate(".stitch-dot", { opacity: [0, 1], delay: stagger(40, { start: 700 }), duration: 600 });
      if (scroll) {
        animate(root, { "--spread": [1, 2.1], ease: "linear", autoplay: onScroll({ target: root, sync: 0.4 }) });
        animate(".sculpt-tilt", { rotateX: [-16, -52], ease: "linear", autoplay: onScroll({ target: root, sync: 0.4 }) });
      }
    });
    return () => scope.revert();
  }, [scroll]);

  return (
    <div ref={ref} aria-hidden className={cn("sculpture relative", className)}
      style={{ "--oval": s.oval, "--tall": s.tall } as React.CSSProperties}>
      <div className="sculpt-tilt absolute inset-0 [transform-style:preserve-3d]">
        <div className="sculpt-spin absolute inset-0 [transform-style:preserve-3d]">
          {s.slices.map((slice, i) => (
            <span key={i} className={cn("slice", s.round ? "rounded-full" : "slice-square")} style={{ "--h": slice.h, "--r": slice.r } as React.CSSProperties} />
          ))}
          {Array.from({ length: s.stitch.count }, (_, i) => {
            // Stitches sit on the same oval as the slices: wide side to side, longer front to back.
            const a = (2 * Math.PI * i) / s.stitch.count;
            // Rounded so the server and browser print the same value (no hydration mismatch).
            const x = +(s.stitch.r * Math.sin(a)).toFixed(4);
            const z = +(s.stitch.r * Math.cos(a) * s.oval).toFixed(4);
            return <span key={`d${i}`} className="stitch-dot" style={{ "--h": s.stitch.h, "--x": x, "--z": z } as React.CSSProperties} />;
          })}
        </div>
      </div>
    </div>
  );
}
