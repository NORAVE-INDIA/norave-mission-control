"use client";

import { useCallback, useEffect, useLayoutEffect, useRef } from "react";

// Pixel canvas helpers adapted from Pixel Select by lumesec (21st.dev).

export interface PixelFrame {
  clear(): void;
  /** A square pixel of `size` css px at (x, y), snapped to whole pixels. */
  dot(x: number, y: number, color: string, alpha: number, size: number): void;
  /** Keeps later drawing inside this rectangle until the frame ends. */
  clip(x: number, y: number, w: number, h: number): void;
  /** Colours read from the canvas element's CSS, so they follow the theme. */
  palette: { accent: string };
  /** Seconds since the last frame, capped so a slow tab never jumps. */
  delta: number;
  width: number;
  height: number;
  /** The canvas box on screen, to place things measured with getBoundingClientRect. */
  rect: DOMRect;
}

export function prefersReducedMotion(): boolean {
  return typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/** One step of a damped spring (semi implicit Euler). `damping` is the damping ratio, 1 is critical. */
export function springEuler(state: { position: number; velocity: number }, target: number, dt: number, stiffness: number, damping: number) {
  const omega = Math.sqrt(stiffness);
  const accel = stiffness * (target - state.position) - 2 * damping * omega * state.velocity;
  state.velocity += accel * dt;
  state.position += state.velocity * dt;
}

/**
 * Draws on a canvas that fills its CSS box at device resolution. `draw` returns
 * true while it still needs frames; `redraw` asks for a new run of frames.
 */
export function usePixelCanvas(draw: (frame: PixelFrame) => boolean) {
  const ref = useRef<HTMLCanvasElement>(null);
  const drawRef = useRef(draw);
  const raf = useRef(0);
  const last = useRef(-1);

  useLayoutEffect(() => {
    drawRef.current = draw;
  });

  const redraw = useCallback(() => {
    const frame = (now: number) => {
      raf.current = 0;
      const canvas = ref.current;
      const ctx = canvas?.getContext("2d");
      if (!canvas || !ctx) return;
      const rect = canvas.getBoundingClientRect();
      const dpr = Math.min(Math.max(window.devicePixelRatio || 1, 1), 3);
      const w = Math.round(rect.width * dpr);
      const h = Math.round(rect.height * dpr);
      if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
      }
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      const delta = last.current < 0 ? 1 / 60 : Math.min((now - last.current) / 1000, 1 / 30);
      last.current = now;
      let clipped = false;
      const more = drawRef.current({
        clear: () => {
          ctx.clearRect(0, 0, rect.width, rect.height);
        },
        dot: (x, y, color, alpha, size) => {
          ctx.globalAlpha = alpha;
          ctx.fillStyle = color;
          ctx.fillRect(Math.round(x), Math.round(y), size, size);
        },
        clip: (x, y, cw, ch) => {
          ctx.save();
          clipped = true;
          ctx.beginPath();
          ctx.rect(x, y, cw, ch);
          ctx.clip();
        },
        palette: { accent: getComputedStyle(canvas).color },
        delta,
        width: rect.width,
        height: rect.height,
        rect,
      });
      if (clipped) ctx.restore();
      ctx.globalAlpha = 1;
      if (more) raf.current = requestAnimationFrame(frame);
      else last.current = -1;
    };
    if (!raf.current) raf.current = requestAnimationFrame(frame);
  }, []);

  useEffect(() => {
    const canvas = ref.current;
    const ro = canvas && typeof ResizeObserver === "function" ? new ResizeObserver(redraw) : null;
    if (canvas) ro?.observe(canvas);
    return () => {
      ro?.disconnect();
      if (raf.current) cancelAnimationFrame(raf.current);
      raf.current = 0;
    };
  }, [redraw]);

  return { ref, redraw };
}
