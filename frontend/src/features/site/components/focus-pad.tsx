"use client";

import { useRef } from "react";

import { cn } from "@/lib/utils";

import { pointInBox } from "../lib/focus";
import { FocusStepper } from "./focus-stepper";

type Point = { x: number; y: number };
type Props = {
  /** Null while the address of a photograph just picked is looked up. */
  url: string | null;
  x: number;
  y: number;
  disabled: boolean;
  /** Said between the photograph and the steppers. */
  hint: string;
  onChange: (at: Point) => void;
  className?: string;
};

/** A photograph with the point that must always stay in view: tap where it is, or use the steppers without a pointer. */
export function FocusPad({ url, x, y, disabled, hint, onChange, className }: Props) {
  const box = useRef<HTMLDivElement>(null);
  return (
    <>
      <div ref={box} className={cn("relative w-full max-w-md overflow-hidden bg-surface-strong ring-1 ring-border", className)}>
        {url ? (
          // Served from the media bucket, already resized.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={url} alt="" width={960} height={600} decoding="async" className="block h-auto w-full" />
        ) : (
          <div className="aspect-video w-full animate-pulse bg-surface-strong motion-reduce:animate-none" />
        )}
        <button
          type="button"
          aria-label="Place the focus point. Click or tap the photograph where the most important part is."
          disabled={disabled}
          onClick={(e) => box.current && onChange(pointInBox(e.clientX, e.clientY, box.current.getBoundingClientRect()))}
          className="absolute inset-0 cursor-crosshair outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset disabled:cursor-default"
        />
        <span aria-hidden className="pointer-events-none absolute size-5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-background bg-foreground/60 ring-1 ring-foreground" style={{ left: `${x}%`, top: `${y}%` }} />
      </div>
      <p className="text-xs text-muted-foreground">{hint}</p>
      <div className="flex flex-wrap gap-4">
        <FocusStepper label="Focus X" value={x} disabled={disabled} onChange={(n) => onChange({ x: n, y })} />
        <FocusStepper label="Focus Y" value={y} disabled={disabled} onChange={(n) => onChange({ x, y: n })} />
      </div>
    </>
  );
}
