"use client";

import { animate, motion, useMotionValue, useReducedMotion, useTransform } from "motion/react";
import { useEffect, useId, useState } from "react";

import { cn } from "@/lib/utils";

import { TRAIL_ON } from "./config";

/** Where a tap on a dot leads: a menu tab to its list's row, a row to the part of its sheet. */
const NEXT = { tab: "row", row: "part" } as const;
/** How long the trail waits for the next dot to appear (the list loading, the sheet loading its order); another tap ends the wait. */
const WAIT_MS = 6000;
/** How long the head takes from the tapped dot to the dot waiting. */
const DRAW_S = 0.5;
const EASE_OUT = [0.23, 1, 0.32, 1] as const;
/** On screen movement eases in and out: it leaves the tapped dot gently and slows into the next. */
const EASE_IN_OUT = [0.77, 0, 0.175, 1] as const;
/** The landing: a push of this speed on a stiff spring, damped to about 0.4 of critical, so one small bounce. */
const LAND_SPRING = { type: "spring", velocity: 24, stiffness: 600, damping: 20 } as const;

type Point = { x: number; y: number };
type Trail = { id: number; d: string; from: Point; to: Point; target: Element; loud: boolean };

function centre(el: Element): Point {
  const r = el.getBoundingClientRect();
  return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
}

function shown(el: Element) {
  const r = el.getBoundingClientRect();
  return r.width > 0 && r.height > 0;
}

/** A soft curve from one dot to the next, bending along the longer direction. */
export function trailPath(a: Point, b: Point) {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  if (Math.abs(dx) >= Math.abs(dy)) return `M ${a.x} ${a.y} C ${a.x + dx / 2} ${a.y}, ${b.x - dx / 2} ${b.y}, ${b.x} ${b.y}`;
  return `M ${a.x} ${a.y} C ${a.x} ${a.y + dy / 2}, ${b.x} ${b.y - dy / 2}, ${b.x} ${b.y}`;
}

/**
 * Waits for the first new dot of a place to show and hold still (the list loads, the sheet slides in, the part
 * scrolls into view), scrolling it into view once if it lands below the fold. Dots already on screen at the tap
 * belong to the page being left. null if none comes in time or another tap took over.
 */
function nextDot(at: "row" | "part", before: Set<Element>, signal: AbortSignal) {
  return new Promise<Element | null>((resolve) => {
    const start = performance.now();
    let last = "";
    let still = 0;
    let scrolled = false;
    const tick = () => {
      if (signal.aborted || performance.now() - start > WAIT_MS) return resolve(null);
      const el = [...document.querySelectorAll(`[data-dot="${at}"]`)].find((d) => !before.has(d) && shown(d));
      if (el) {
        const r = el.getBoundingClientRect();
        if (!scrolled && (r.top < 0 || r.bottom > window.innerHeight)) {
          scrolled = true;
          el.scrollIntoView({ block: "center", behavior: "smooth" });
        }
        const spot = `${Math.round(r.left)},${Math.round(r.top)}`;
        still = spot === last ? still + 1 : 0;
        last = spot;
        if (still >= 4) return resolve(el);
      }
      requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
  });
}

/**
 * Blinking Dot's trail (BD-2, 21st.dev's Gradient Tracing made one shot, in our tokens): a tap on a tab
 * or row that holds a dot draws a thin line from that dot to the next one it leads to, once, then gives way to it.
 * One fixed layer over the page, hidden from screen readers and never in the way of a tap. Keyboard taps and reduced
 * motion get no trail; TRAIL_ON turns it off.
 */
export function DotTrail() {
  const reduce = useReducedMotion();
  const [trail, setTrail] = useState<Trail | null>(null);

  useEffect(() => {
    if (!TRAIL_ON || reduce) return;
    let run: AbortController | undefined;
    const onClick = async (e: MouseEvent) => {
      run?.abort(); // any other tap ends a trail still waiting, so it never lands on a page moved on to
      if (e.detail === 0) return; // Enter or Space: never animate what the keyboard does
      const host = e.target instanceof Element ? e.target.closest("a, button, tr") : null;
      const pick = (el: Element | null | undefined) => el?.querySelector<HTMLElement>('[data-dot="tab"], [data-dot="row"]');
      // A tap on a row's own link (a product's name) leads from that row's dot too.
      const dot = pick(host) ?? (host?.tagName === "A" ? pick(host.parentElement?.closest("tr")) : null);
      if (!dot) return;
      const mine = new AbortController();
      run = mine;
      const next = NEXT[dot.dataset.dot as keyof typeof NEXT];
      const from = centre(dot);
      const loud = dot.dataset.loud !== undefined;
      const to = await nextDot(next, new Set(document.querySelectorAll(`[data-dot="${next}"]`)), mine.signal);
      if (!to || mine.signal.aborted) return;
      const end = centre(to);
      setTrail({ id: performance.now(), d: trailPath(from, end), from, to: end, target: to, loud });
    };
    document.addEventListener("click", onClick, true);
    return () => {
      document.removeEventListener("click", onClick, true);
      run?.abort();
    };
  }, [reduce]);

  if (!trail) return null;
  return (
    <svg aria-hidden className={cn("pointer-events-none fixed inset-0 z-[60] size-full", trail.loud ? "text-danger" : "text-foreground")}>
      <TrailLine key={trail.id} trail={trail} onDone={() => setTrail(null)} />
    </svg>
  );
}

/**
 * The dot the trail lands on takes the hit: one push (the head's speed) on a spring that holds it at its size, so it
 * swells, dips a little and settles, real spring physics; a second landing mid bounce carries on from where it is.
 */
function land(dot: Element) {
  void animate(dot, { scale: 1 }, LAND_SPRING);
}

/**
 * Gradient Tracing (preetsuthar17 on 21st.dev), one shot: a faint base line and the same line stroked by a moving
 * gradient whose bright head runs ahead and fades into its tail. The head eases out of the tapped dot and into the
 * dot waiting, which bounces as it lands; then the tail catches up and the trail fades.
 */
function TrailLine({ trail, onDone }: { trail: Trail; onDone: () => void }) {
  const glow = useId();
  const { from, to } = trail;
  const head = useMotionValue(0);
  const tail = useMotionValue(0);
  const fade = useMotionValue(1);
  const ringR = useMotionValue(3);
  const ringO = useMotionValue(0);
  const x1 = useTransform(head, (h) => from.x + (to.x - from.x) * h);
  const y1 = useTransform(head, (h) => from.y + (to.y - from.y) * h);
  const x2 = useTransform(tail, (t) => from.x + (to.x - from.x) * t);
  const y2 = useTransform(tail, (t) => from.y + (to.y - from.y) * t);

  useEffect(() => {
    let alive = true;
    void (async () => {
      void animate(tail, 0.5, { duration: DRAW_S, ease: EASE_IN_OUT });
      await animate(head, 1, { duration: DRAW_S, ease: EASE_IN_OUT });
      if (!alive) return;
      land(trail.target);
      void animate(ringR, 12, { duration: 0.4, ease: EASE_OUT });
      void animate(ringO, [0, 0.6, 0], { duration: 0.4, ease: EASE_OUT });
      void animate(tail, 1, { duration: 0.3, ease: EASE_OUT });
      await animate(fade, 0, { delay: 0.15, duration: 0.25 });
      if (alive) onDone();
    })();
    return () => {
      alive = false;
    };
    // Runs once per trail: the component is keyed by it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <motion.g style={{ opacity: fade }}>
      <defs>
        <motion.linearGradient id={glow} gradientUnits="userSpaceOnUse" x1={x1} y1={y1} x2={x2} y2={y2}>
          <stop stopColor="currentColor" stopOpacity={0} />
          <stop stopColor="currentColor" />
          <stop offset="1" stopColor="currentColor" stopOpacity={0} />
        </motion.linearGradient>
      </defs>
      <motion.path d={trail.d} fill="none" stroke="currentColor" strokeOpacity={0.2} strokeWidth={1.5} strokeLinecap="round" style={{ pathLength: head }} />
      <path d={trail.d} fill="none" stroke={`url(#${glow})`} strokeWidth={2} strokeLinecap="round" />
      {/* Where it lands: a ring that opens around the dot waiting there. */}
      <motion.circle cx={to.x} cy={to.y} fill="none" stroke="currentColor" strokeWidth={1.5} r={ringR} style={{ opacity: ringO }} />
    </motion.g>
  );
}
