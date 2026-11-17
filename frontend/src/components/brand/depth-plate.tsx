"use client";

import Image from "next/image";
import { domAnimation, LazyMotion, m, useMotionValue, useReducedMotion, useScroll, useSpring, useTransform } from "motion/react";
import { useRef } from "react";

import { cn } from "@/lib/utils";

import { BrandRule } from "./brand-rule";

type Props = {
  /** A photo in public/brand, for example "/brand/boots.webp". */
  src: string;
  /** Small editorial plate number, for example "No. 01". */
  plate: string;
  eyebrow: string;
  title: string;
  subtitle?: string;
  /** h1 on a page whose plate is its title, otherwise a paragraph (the page has its own h1). */
  heading?: "h1" | "p";
  /** Sizing, for example "h-72 lg:h-96". */
  className?: string;
  priority?: boolean;
  /** Where the horse sits: in a dark corner in light ink, up in a pale sky in dark ink, or not shown. */
  mark?: "night-light" | "sky-dark" | "none";
  /** Which part of the photo stays in frame, as a CSS object position, for example "50% 70%". */
  focus?: string;
  /** What the pointer does: tilts the whole plate in 3D, or slowly zooms the photo and drifts it toward the pointer. */
  hover?: "tilt" | "zoom";
};

const MARK = {
  "night-light": "on-photo right-[6%] top-[9%] hidden size-32 opacity-30 sm:block lg:size-40",
  "sky-dark": "on-sky right-[7%] top-[7%] size-24 opacity-30 sm:size-32 lg:size-44",
} as const;

const SPRING = { stiffness: 140, damping: 22, mass: 0.6 };
/** Slow and settled, so the zoom reads as a breath rather than a snap. */
const ZOOM_SPRING = { stiffness: 50, damping: 20, mass: 1 };

/**
 * An editorial photo plate built in three depth layers: the photo at the back, the
 * NORAVE horse in the middle and the words in front. Scrolling sinks and slowly
 * zooms the photo while the horse turns; the pointer tilts the whole plate a few
 * degrees so the layers separate in 3D. Still for people who ask for less motion.
 */
export function DepthPlate({ src, plate, eyebrow, title, subtitle, heading = "p", className, priority, mark = "night-light", focus = "50% 50%", hover = "tilt" }: Props) {
  const ref = useRef<HTMLElement>(null);
  const still = useReducedMotion() ?? false;

  const { scrollYProgress } = useScroll({ target: ref, offset: ["start start", "end start"] });
  const photoY = useTransform(scrollYProgress, [0, 1], ["0%", "16%"]);
  const photoScale = useTransform(scrollYProgress, [0, 1], [1.02, 1.14]);
  const horseTurn = useTransform(scrollYProgress, [0, 1], [-18, 32]);
  const wordsY = useTransform(scrollYProgress, [0, 1], ["0%", "-35%"]);
  const wordsFade = useTransform(scrollYProgress, [0, 0.75], [1, 0]);

  const px = useMotionValue(0);
  const py = useMotionValue(0);
  const tiltX = useSpring(useTransform(py, [-0.5, 0.5], [2.5, -2.5]), SPRING);
  const tiltY = useSpring(useTransform(px, [-0.5, 0.5], [-3.5, 3.5]), SPRING);

  const over = useMotionValue(0);
  const zoom = useSpring(useTransform(over, [0, 1], [1, 1.06]), ZOOM_SPRING);
  const driftX = useSpring(useTransform(px, [-0.5, 0.5], [10, -10]), ZOOM_SPRING);
  const driftY = useSpring(useTransform(py, [-0.5, 0.5], [6, -6]), ZOOM_SPRING);
  const tilting = !still && hover === "tilt";
  const zooming = !still && hover === "zoom";

  const onMove = (e: React.PointerEvent<HTMLElement>) => {
    if (still || e.pointerType !== "mouse") return;
    const r = e.currentTarget.getBoundingClientRect();
    px.set((e.clientX - r.left) / r.width - 0.5);
    py.set((e.clientY - r.top) / r.height - 0.5);
    over.set(1);
  };
  const onLeave = () => {
    px.set(0);
    py.set(0);
    over.set(0);
  };

  const Heading = heading;
  return (
    <LazyMotion features={domAnimation}>
      <section
        ref={ref}
        onPointerMove={onMove}
        onPointerLeave={onLeave}
        className={cn("relative isolate overflow-hidden bg-ink [perspective:1400px]", className)}
      >
        <m.div className="absolute inset-0 [transform-style:preserve-3d]" style={tilting ? { rotateX: tiltX, rotateY: tiltY } : undefined}>
          <m.div className="brand-settle absolute -inset-[4%]" style={still ? undefined : { y: photoY, scale: photoScale }}>
            <m.div className="absolute inset-0" style={zooming ? { scale: zoom, x: driftX, y: driftY } : undefined}>
              <Image src={src} alt="" fill priority={priority} sizes="(min-width: 1024px) 70vw, 100vw" className="object-cover" style={{ objectPosition: focus }} />
            </m.div>
          </m.div>
          <div className="photo-scrim film-grain absolute inset-0" />
          {mark !== "none" ? (
            <m.span
              aria-hidden
              className={cn("horse-mark absolute [transform:translateZ(70px)]", MARK[mark])}
              style={still ? undefined : { rotateY: horseTurn }}
            />
          ) : null}
          <m.div
            className="on-photo relative z-10 flex h-full flex-col justify-end gap-3 p-6 [transform:translateZ(40px)] sm:p-10 lg:p-12"
            style={still ? undefined : { y: wordsY, opacity: wordsFade }}
          >
            <p className="brand-rise tracking-label text-[0.65rem] uppercase opacity-80">
              {plate} <span className="mx-2 opacity-60">·</span> {eyebrow}
            </p>
            <Heading className="brand-rise font-luxe max-w-2xl text-3xl leading-[1.05] font-light text-balance sm:text-5xl lg:text-6xl [animation-delay:120ms]">
              {title}
            </Heading>
            <BrandRule className="brand-rise max-w-xs opacity-70 [animation-delay:220ms]" />
            {subtitle ? <p className="brand-rise max-w-md text-sm opacity-80 [animation-delay:300ms]">{subtitle}</p> : null}
          </m.div>
        </m.div>
      </section>
    </LazyMotion>
  );
}
