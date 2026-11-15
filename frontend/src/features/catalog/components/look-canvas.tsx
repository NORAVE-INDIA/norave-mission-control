"use client";

import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { memo, useCallback, useRef, useState } from "react";

import { cn } from "@/lib/utils";

import type { LookPin } from "../api/looks";
import { cardAbove, cardSide, movePin, nudge, pointOnPhoto } from "../lib/look-pins";
import { LookPinCard } from "./look-pin-card";

type Place = { x: number; y: number };

/** How far a pointer may travel and still count as a tap, in pixels. */
const TAP_SLOP = 4;

type PinProps = {
  pin: LookPin;
  number: number;
  selected: boolean;
  disabled: boolean;
  onSelect: (id: string) => void;
  onMove: (id: string, to: Place, final: boolean) => void;
  onRemove: (id: string) => void;
  box: () => DOMRect | null;
};

const Pin = memo(function Pin({ pin, number, selected, disabled, onSelect, onMove, onRemove, box }: PinProps) {
  const still = useReducedMotion() ?? false;
  // Where the finger or cursor took hold, so the pin follows the pointer without jumping to it.
  const drag = useRef<{ dx: number; dy: number; sx: number; sy: number; moved: boolean } | null>(null);
  const side = cardSide(pin.x);
  const above = cardAbove(pin.y);

  const place = (e: React.PointerEvent, final: boolean) => {
    const r = box();
    const d = drag.current;
    if (r && d) onMove(pin.product_id, pointOnPhoto(r, e.clientX - d.dx, e.clientY - d.dy), final);
  };
  return (
    <div className="absolute z-10 size-0" style={{ left: `${pin.x * 100}%`, top: `${pin.y * 100}%` }}>
      <button
        type="button"
        aria-label={`Pin ${number}, ${pin.name}. ${disabled ? "" : "Drag or use the arrow keys to move it. Press Delete to remove it."}`}
        aria-pressed={selected}
        onPointerDown={(e) => {
          if (disabled) return;
          e.stopPropagation();
          const r = box();
          drag.current = { dx: r ? e.clientX - (r.left + pin.x * r.width) : 0, dy: r ? e.clientY - (r.top + pin.y * r.height) : 0, sx: e.clientX, sy: e.clientY, moved: false };
          e.currentTarget.setPointerCapture(e.pointerId);
          onSelect(pin.product_id);
        }}
        onPointerMove={(e) => {
          const d = drag.current;
          if (!d) return;
          if (!d.moved && Math.hypot(e.clientX - d.sx, e.clientY - d.sy) < TAP_SLOP) return;
          d.moved = true;
          place(e, false);
        }}
        onPointerUp={(e) => {
          const d = drag.current;
          drag.current = null;
          if (d?.moved) onMove(pin.product_id, pointOnPhoto(box() ?? { left: 0, top: 0, width: 0, height: 0 }, e.clientX - d.dx, e.clientY - d.dy), true);
        }}
        onPointerCancel={() => {
          drag.current = null;
        }}
        onClick={(e) => {
          e.stopPropagation();
          onSelect(pin.product_id);
        }}
        onKeyDown={(e) => {
          if (disabled) return;
          if (e.key === "Delete" || e.key === "Backspace") {
            e.preventDefault();
            onRemove(pin.product_id);
            return;
          }
          const next = nudge(pin, e.key, e.shiftKey);
          if (next) {
            e.preventDefault();
            onMove(pin.product_id, next, true);
          }
        }}
        className={cn(
          "absolute -top-4 -left-4 flex size-8 touch-none items-center justify-center rounded-full border-2 text-xs font-medium tabular-nums outline-none transition-transform duration-150 ease-out focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background active:scale-95 [@media(pointer:coarse)]:-top-[22px] [@media(pointer:coarse)]:-left-[22px] [@media(pointer:coarse)]:size-11",
          selected ? "border-background bg-foreground text-background" : "border-foreground bg-background text-foreground",
          disabled ? "cursor-default" : "cursor-grab active:cursor-grabbing",
        )}
      >
        {number}
      </button>
      <AnimatePresence>
        {selected ? (
          <motion.div
            key="card"
            initial={still ? false : { opacity: 0, scale: 0.95 }}
            animate={{ opacity: 1, scale: 1 }}
            exit={still ? { opacity: 0 } : { opacity: 0, scale: 0.95 }}
            transition={{ duration: 0.15, ease: [0.23, 1, 0.32, 1] }}
            className={cn("absolute z-20", side === "right" ? "left-6 origin-left" : "right-6 origin-right", above ? "bottom-0" : "top-0")}
          >
            <LookPinCard pin={pin} />
          </motion.div>
        ) : null}
      </AnimatePresence>
    </div>
  );
});

type CanvasProps = {
  src: string | null;
  alt: string;
  pins: readonly LookPin[];
  selected: string | null;
  disabled: boolean;
  /** Where a tap on the photo landed, to start a new pin. */
  onAdd: (at: Place) => void;
  onSelect: (id: string | null) => void;
  /** Called while dragging with final false, and once at the end with final true. */
  onMove: (pins: LookPin[], final: boolean) => void;
  onRemove: (id: string) => void;
  /** A dropped pin waiting for its product. */
  pending: Place | null;
};

/** The photo large, with its pins. A tap drops a pin, a drag moves one, the arrow keys nudge the selected one. */
export function LookCanvas({ src, alt, pins, selected, disabled, onAdd, onSelect, onMove, onRemove, pending }: CanvasProps) {
  const frame = useRef<HTMLDivElement>(null);
  const [loaded, setLoaded] = useState(false);
  // A tap is judged on release, so a finger that starts a scroll (the browser cancels it) adds nothing.
  const tap = useRef<{ id: number; x: number; y: number } | null>(null);
  const box = useCallback(() => frame.current?.getBoundingClientRect() ?? null, []);
  const move = useCallback((id: string, to: Place, final: boolean) => onMove(movePin(pins, id, to), final), [onMove, pins]);

  return (
    <div className="relative mx-auto w-full max-w-xl select-none">
      <div
        ref={frame}
        role="group"
        aria-label="The look photo. Tap or click a spot to tag a product there."
        onPointerDown={(e) => {
          if (disabled || e.target !== e.currentTarget) return;
          tap.current = { id: e.pointerId, x: e.clientX, y: e.clientY };
        }}
        onPointerUp={(e) => {
          const t = tap.current;
          tap.current = null;
          if (disabled || !t || t.id !== e.pointerId || Math.hypot(e.clientX - t.x, e.clientY - t.y) > TAP_SLOP) return;
          const r = box();
          if (r) onAdd(pointOnPhoto(r, e.clientX, e.clientY));
        }}
        onPointerCancel={() => {
          tap.current = null;
        }}
        onClick={(e) => e.target === e.currentTarget && onSelect(null)}
        className={cn("relative w-full touch-manipulation bg-surface-strong ring-1 ring-border", !loaded && "aspect-[2/3]", !disabled && "cursor-crosshair")}
      >
        {src ? (
          // Served from the media bucket, already resized.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={src} alt={alt} draggable={false} onLoad={() => setLoaded(true)} className="pointer-events-none block h-auto w-full" />
        ) : null}
        {pins.map((p, i) => (
          <Pin key={p.product_id} pin={p} number={i + 1} selected={selected === p.product_id} disabled={disabled} onSelect={onSelect} onMove={move} onRemove={onRemove} box={box} />
        ))}
        {pending ? (
          <span aria-hidden className="pointer-events-none absolute z-10 size-8 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-dashed border-foreground bg-background/80" style={{ left: `${pending.x * 100}%`, top: `${pending.y * 100}%` }} />
        ) : null}
      </div>
    </div>
  );
}
