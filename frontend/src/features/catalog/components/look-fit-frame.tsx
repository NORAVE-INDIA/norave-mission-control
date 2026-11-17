"use client";

import { useCallback, useRef } from "react";

import { cn } from "@/lib/utils";

import type { LookFit } from "../api/looks";
import { aspectOf, keyPlace, movePlace, photoBox, type LookPlace } from "../lib/look-fit";

type Drag = { pointer: number; x: number; y: number; start: LookPlace };

type Props = {
  fit: LookFit;
  place: LookPlace;
  onChange: (place: LookPlace) => void;
  /** The id of the text that says how to move the model. */
  hintId: string;
  disabled?: boolean;
};

/**
 * The tall look frame with the cut-out model standing in it. The frame never changes shape: drag the model to move
 * it, or focus the frame and use the arrow keys (Shift for bigger steps) and plus and minus. The checks show what
 * stays see-through, and the dashed lines show where every look's head and feet stand.
 */
export function LookFitFrame({ fit, place, onChange, hintId, disabled = false }: Props) {
  const frame = useRef<HTMLDivElement>(null);
  const drag = useRef<Drag | null>(null);
  const aspect = aspectOf(fit.subject);

  const begin = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      // One finger moves the model; a second finger mid drag is ignored so the model never jumps.
      if (disabled || e.button > 0 || drag.current) return;
      e.preventDefault();
      frame.current?.focus({ preventScroll: true });
      e.currentTarget.setPointerCapture(e.pointerId);
      drag.current = { pointer: e.pointerId, x: e.clientX, y: e.clientY, start: place };
    },
    [disabled, place],
  );

  const move = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      const d = drag.current;
      const el = frame.current;
      if (!d || !el || e.pointerId !== d.pointer) return;
      const b = el.getBoundingClientRect();
      if (b.width === 0 || b.height === 0) return;
      onChange(movePlace(d.start, (e.clientX - d.x) / b.width, (e.clientY - d.y) / b.height, aspect, fit));
    },
    [aspect, fit, onChange],
  );

  const end = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
    if (drag.current?.pointer === e.pointerId) drag.current = null;
  }, []);

  const onKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
    // Browser and system shortcuts (zoom, back, find) are not ours.
    if (disabled || e.ctrlKey || e.metaKey || e.altKey) return;
    const next = keyPlace(place, e.key, e.shiftKey, aspect, fit);
    if (next) {
      e.preventDefault();
      onChange(next);
    }
  };

  const box = photoBox(place, fit.subject, fit.width, fit.height);
  const head = fit.place.y - fit.place.height / 2;
  const feet = fit.place.y + fit.place.height / 2;
  const vars = {
    "--l": `${box.left * 100}%`,
    "--t": `${box.top * 100}%`,
    "--w": `${box.width * 100}%`,
    "--h": `${box.height * 100}%`,
    "--head": `${head * 100}%`,
    "--feet": `${feet * 100}%`,
  } as React.CSSProperties;

  return (
    <div
      ref={frame}
      role="group"
      tabIndex={disabled ? -1 : 0}
      aria-label="The look frame with the model"
      aria-describedby={hintId}
      onKeyDown={onKeyDown}
      onPointerDown={begin}
      onPointerMove={move}
      onPointerUp={end}
      onPointerCancel={end}
      style={vars}
      className={cn(
        "relative mx-auto aspect-[2/3] h-[min(40dvh,26rem)] touch-none sm:h-[min(48dvh,26rem)] overflow-hidden bg-background bg-[repeating-conic-gradient(var(--muted)_0_25%,transparent_0_50%)] bg-size-[16px_16px] ring-1 ring-border outline-none select-none focus-visible:ring-2 focus-visible:ring-ring",
        disabled ? "cursor-default" : "cursor-grab active:cursor-grabbing",
      )}
    >
      {/* eslint-disable-next-line @next/next/no-img-element -- a see-through copy from the media bucket, placed by the frame */}
      <img
        src={fit.image_url}
        alt=""
        width={fit.width}
        height={fit.height}
        draggable={false}
        className="pointer-events-none absolute top-(--t) left-(--l) h-(--h) w-(--w) max-w-none"
      />
      <span aria-hidden className="pointer-events-none absolute inset-x-0 top-(--head) border-t border-dashed border-primary/45" />
      <span aria-hidden className="pointer-events-none absolute inset-x-0 top-(--feet) border-t border-dashed border-primary/45" />
      <span aria-hidden className="pointer-events-none absolute inset-y-0 left-1/2 border-l border-dashed border-primary/25" />
    </div>
  );
}
