"use client";

import Image from "next/image";
import { animate, type AnimationPlaybackControls, domAnimation, LazyMotion, m, useMotionValue, useReducedMotion, useScroll, useSpring, useTransform } from "motion/react";
import { useEffect, useRef, useState } from "react";

import { cn } from "@/lib/utils";

import { BrandRule } from "./brand-rule";

type Props = {
  /** A photo in public/brand, for example "/brand/boots.webp". */
  src: string;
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
  /** Where the photo sits inside the plate on wide screens, for example "lg:left-[42%]"; the rest shows it soft and dark behind the words. */
  photoFrame?: string;
  /** Several photos shown in turn, each with its own focus, in place of src and focus. */
  photos?: readonly { src: string; focus: string }[];
  /** What the pointer does: tilts the whole plate in 3D, or slowly zooms the photo and drifts it toward the pointer. */
  hover?: "tilt" | "zoom";
};

const MARK = {
  "night-light": "on-photo right-[6%] top-[9%] hidden size-32 opacity-30 sm:block lg:size-40",
  "sky-dark": "on-sky right-[7%] top-[7%] size-24 opacity-30 sm:size-32 lg:size-44",
} as const;

/** How long each photo of a carousel stays before the next fades in, in seconds. */
const HOLD = 7;

const SPRING = { stiffness: 140, damping: 22, mass: 0.6 };
/** Slow and settled, so the zoom reads as a breath rather than a snap. */
const ZOOM_SPRING = { stiffness: 50, damping: 20, mass: 1 };

/**
 * An editorial photo plate built in three depth layers: the photo at the back, the
 * NORAVE horse in the middle and the words in front. Scrolling sinks and slowly
 * zooms the photo while the horse turns; the pointer tilts the whole plate a few
 * degrees so the layers separate in 3D. Still for people who ask for less motion.
 */
export function DepthPlate({ src, eyebrow, title, subtitle, heading = "p", className, priority, mark = "night-light", focus = "50% 50%", hover = "tilt", photos, photoFrame }: Props) {
  const [shown, setShown] = useState(0);
  const list = photos?.length ? photos : [{ src, focus }];
  const turning = !!photos && photos.length > 1;
  const still = useReducedMotion() ?? false;
  // The current photo's progress, 0 to 1; paused while the pointer rests on the plate.
  const fill = useMotionValue(0);
  const run = useRef<AnimationPlaybackControls | null>(null);
  const resting = useRef(false);
  useEffect(() => {
    fill.set(0);
    if (!turning || still) return;
    const c = animate(fill, 1, { duration: HOLD, ease: "linear", onComplete: () => setShown((i) => (i + 1) % list.length) });
    if (resting.current) c.pause();
    run.current = c;
    return () => c.stop();
  }, [shown, turning, still, fill, list.length]);
  const ref = useRef<HTMLElement>(null);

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
  const onEnter = (e: React.PointerEvent<HTMLElement>) => {
    if (e.pointerType !== "mouse") return;
    resting.current = true;
    run.current?.pause();
  };
  const onLeave = () => {
    resting.current = false;
    run.current?.play();
    px.set(0);
    py.set(0);
    over.set(0);
  };

  const Heading = heading;
  return (
    <LazyMotion features={domAnimation}>
      <section
        ref={ref}
        onPointerEnter={onEnter}
        onPointerMove={onMove}
        onPointerLeave={onLeave}
        className={cn("relative isolate overflow-hidden bg-ink [perspective:1400px]", className)}
      >
        <m.div className="absolute inset-0 [transform-style:preserve-3d]" style={tilting ? { rotateX: tiltX, rotateY: tiltY } : undefined}>
          {photoFrame ? (
            // The framed photo leaves the rest of the plate bare on wide screens: the same photo, soft and dark, fills it.
            <div aria-hidden className="absolute inset-0 max-lg:hidden">
              {list.map((p, i) => (
                <m.div key={p.src} className="absolute -inset-[8%]" initial={false} animate={{ opacity: i === shown ? 1 : 0 }} transition={{ duration: 1.2, ease: [0.23, 1, 0.32, 1] }}>
                  <Image src={p.src} alt="" fill sizes="70vw" className="object-cover blur-2xl" style={{ objectPosition: p.focus }} />
                </m.div>
              ))}
              <div className="photo-side absolute inset-0" />
            </div>
          ) : null}
          <m.div className={cn("brand-settle absolute -inset-[4%]", photoFrame)} style={still ? undefined : { y: photoY, scale: photoScale }}>
            <m.div className="absolute inset-0" style={zooming ? { scale: zoom, x: driftX, y: driftY } : undefined}>
              {list.map((p, i) => (
                <m.div
                  key={p.src}
                  className="absolute inset-0"
                  initial={false}
                  animate={{ opacity: i === shown ? 1 : 0, scale: turning && !still && i === shown ? 1.06 : 1 }}
                  transition={{ opacity: { duration: 1.2, ease: [0.23, 1, 0.32, 1] }, scale: { duration: i === shown ? HOLD + 1.2 : 1.2, ease: "linear" } }}
                >
                  {/* objectPosition: the photo's focus point, which no class can hold */}
                  <Image src={p.src} alt="" fill priority={priority && i === 0} sizes="(min-width: 1024px) 70vw, 100vw" className="object-cover" style={{ objectPosition: p.focus }} />
                </m.div>
              ))}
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
              {eyebrow}
            </p>
            <Heading className="brand-rise font-luxe max-w-2xl text-3xl leading-[1.05] font-light text-balance sm:text-5xl lg:text-6xl [animation-delay:120ms]">
              {title}
            </Heading>
            <BrandRule className="brand-rise max-w-xs opacity-70 [animation-delay:220ms]" />
            {subtitle ? <p className="brand-rise max-w-md text-sm opacity-80 [animation-delay:300ms]">{subtitle}</p> : null}
            {turning ? (
              <div className="brand-rise mt-2 flex max-w-xs gap-2 [animation-delay:380ms]">
                {list.map((p, i) => (
                  <button
                    key={p.src}
                    type="button"
                    aria-label={`Show photo ${i + 1} of ${list.length}`}
                    aria-current={i === shown}
                    onClick={() => setShown(i)}
                    className="group flex h-11 flex-1 items-center"
                  >
                    <span className="relative h-px w-full overflow-hidden bg-current/30 transition-[height] group-hover:h-0.5">
                      {i === shown ? (
                        <m.span className="absolute inset-0 origin-left bg-current" style={{ scaleX: still ? 1 : fill }} />
                      ) : i < shown ? (
                        <span className="absolute inset-0 bg-current/70" />
                      ) : null}
                    </span>
                  </button>
                ))}
              </div>
            ) : null}
          </m.div>
        </m.div>
      </section>
    </LazyMotion>
  );
}
