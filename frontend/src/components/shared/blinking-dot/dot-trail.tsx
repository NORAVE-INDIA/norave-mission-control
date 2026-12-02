"use client";

import { motion, useReducedMotion } from "motion/react";
import { useEffect, useId, useState } from "react";

import { cn } from "@/lib/utils";

import { TRAIL_ON } from "./config";

/** Where a tap on a dot leads: a menu tab to its list's row, a row to the part of its sheet. */
const NEXT = { tab: "row", row: "part" } as const;
/** How long the trail waits for the next dot to appear (the list loading, the sheet loading its order); another tap ends the wait. */
const WAIT_MS = 6000;
/** The base line draws in DRAW_S; the gradient head runs on for GLIDE_S (it reaches the target dot at DRAW_S). */
const DRAW_S = 0.45;
const GLIDE_S = DRAW_S * 2;
const EASE_OUT = [0.23, 1, 0.32, 1] as const;

type Point = { x: number; y: number };
type Trail = { id: number; d: string; from: Point; to: Point; loud: boolean };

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
      const dot = host?.querySelector<HTMLElement>('[data-dot="tab"], [data-dot="row"]');
      if (!dot) return;
      const mine = new AbortController();
      run = mine;
      const next = NEXT[dot.dataset.dot as keyof typeof NEXT];
      const from = centre(dot);
      const loud = dot.dataset.loud !== undefined;
      const to = await nextDot(next, new Set(document.querySelectorAll(`[data-dot="${next}"]`)), mine.signal);
      if (!to || mine.signal.aborted) return;
      const end = centre(to);
      setTrail({ id: performance.now(), d: trailPath(from, end), from, to: end, loud });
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
 * Gradient Tracing (preetsuthar17 on 21st.dev), one shot: a faint base line drawing in, and the same line stroked by
 * a moving gradient whose bright head runs ahead and fades into a tail. The head runs twice the distance in GLIDE_S,
 * so it reaches the target dot at DRAW_S, as the base line completes, and the tail follows it in.
 */
function TrailLine({ trail, onDone }: { trail: Trail; onDone: () => void }) {
  const glow = useId();
  const { from, to } = trail;
  const dx = to.x - from.x;
  const dy = to.y - from.y;
  return (
    <motion.g initial={{ opacity: 1 }} animate={{ opacity: 0 }} transition={{ delay: GLIDE_S - 0.15, duration: 0.25 }} onAnimationComplete={onDone}>
      <defs>
        <motion.linearGradient
          id={glow}
          gradientUnits="userSpaceOnUse"
          initial={{ x1: from.x, y1: from.y, x2: from.x, y2: from.y }}
          animate={{ x1: from.x + 2 * dx, y1: from.y + 2 * dy, x2: to.x, y2: to.y }}
          transition={{ duration: GLIDE_S, ease: "linear" }}
        >
          <stop stopColor="currentColor" stopOpacity={0} />
          <stop stopColor="currentColor" />
          <stop offset="1" stopColor="currentColor" stopOpacity={0} />
        </motion.linearGradient>
      </defs>
      <motion.path d={trail.d} fill="none" stroke="currentColor" strokeOpacity={0.2} strokeWidth={1.5} strokeLinecap="round" initial={{ pathLength: 0 }} animate={{ pathLength: 1 }} transition={{ duration: DRAW_S, ease: "linear" }} />
      <path d={trail.d} fill="none" stroke={`url(#${glow})`} strokeWidth={2} strokeLinecap="round" />
      {/* Where it lands: a ring that opens around the dot waiting there. */}
      <motion.circle
        cx={to.x}
        cy={to.y}
        fill="none"
        stroke="currentColor"
        strokeWidth={1.5}
        initial={{ r: 3, opacity: 0 }}
        animate={{ r: 12, opacity: [0, 0.6, 0] }}
        transition={{ delay: DRAW_S * 0.9, duration: 0.4, ease: EASE_OUT }}
      />
    </motion.g>
  );
}
