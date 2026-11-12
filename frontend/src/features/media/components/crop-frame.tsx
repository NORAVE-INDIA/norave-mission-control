"use client";

import { useCallback, useRef } from "react";

import { cn } from "@/lib/utils";

import type { CropRect } from "../api/schemas";
import { moveCrop, nudgeCrop, resizeFromCorner, scaleCrop, toShare, type Corner, type Size } from "../lib/crop";

type Drag = { mode: "move" | Corner; startX: number; startY: number; start: CropRect };

type Props = {
  src: string;
  /** The real size of the image, so the ratio is locked in true pixels. */
  img: Size;
  ratio: number;
  rect: CropRect;
  onChange: (rect: CropRect) => void;
  /** Says which crop this is, for example "Square crop frame". */
  label: string;
  hintId: string;
  disabled?: boolean;
};

const CORNERS: { id: Corner; place: string; cursor: string }[] = [
  { id: "nw", place: "-top-[18px] -left-[18px]", cursor: "cursor-nwse-resize" },
  { id: "ne", place: "-top-[18px] -right-[18px]", cursor: "cursor-nesw-resize" },
  { id: "sw", place: "-bottom-[18px] -left-[18px]", cursor: "cursor-nesw-resize" },
  { id: "se", place: "-right-[18px] -bottom-[18px]", cursor: "cursor-nwse-resize" },
];

/**
 * The image with a frame locked to one shape. Drag the frame to move it, drag a corner to resize,
 * or focus it and use the arrow keys (Shift for bigger steps) and plus and minus.
 */
export function CropFrame({ src, img, ratio, rect, onChange, label, hintId, disabled = false }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLDivElement>(null);
  const drag = useRef<Drag | null>(null);

  const begin = useCallback(
    (mode: Drag["mode"]) => (e: React.PointerEvent<HTMLElement>) => {
      if (disabled || e.button > 0) return;
      e.stopPropagation();
      e.preventDefault();
      // preventDefault also stops the browser focusing the frame, so focus it here: after a
      // click or drag the arrow keys and plus and minus keep working, as the hint says.
      frame.current?.focus({ preventScroll: true });
      e.currentTarget.setPointerCapture(e.pointerId);
      drag.current = { mode, startX: e.clientX, startY: e.clientY, start: rect };
    },
    [disabled, rect],
  );

  const move = useCallback(
    (e: React.PointerEvent<HTMLElement>) => {
      const d = drag.current;
      const el = box.current;
      if (!d || !el) return;
      const b = el.getBoundingClientRect();
      if (b.width === 0 || b.height === 0) return;
      if (d.mode === "move") onChange(moveCrop(d.start, (e.clientX - d.startX) / b.width, (e.clientY - d.startY) / b.height));
      else onChange(resizeFromCorner(d.start, d.mode, toShare(e.clientX, e.clientY, b), img, ratio));
    },
    [img, ratio, onChange],
  );

  const end = useCallback(() => {
    drag.current = null;
  }, []);

  const onKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
    // Browser and system shortcuts (zoom, back, find) are not ours.
    if (disabled || e.ctrlKey || e.metaKey || e.altKey) return;
    const moved = nudgeCrop(rect, e.key, e.shiftKey);
    if (moved) {
      e.preventDefault();
      onChange(moved);
    } else if (e.key === "+" || e.key === "=") {
      e.preventDefault();
      onChange(scaleCrop(rect, 1.05, img, ratio));
    } else if (e.key === "-" || e.key === "_") {
      e.preventDefault();
      onChange(scaleCrop(rect, 1 / 1.05, img, ratio));
    }
  };

  const vars = { "--x": `${rect.x * 100}%`, "--y": `${rect.y * 100}%`, "--w": `${rect.w * 100}%`, "--h": `${rect.h * 100}%` } as React.CSSProperties;

  return (
    <div ref={box} className="relative mx-auto w-fit max-w-full overflow-hidden bg-surface-strong select-none">
      {/* eslint-disable-next-line @next/next/no-img-element -- a large size from the media bucket, shown under the frame */}
      <img src={src} alt="" width={img.w} height={img.h} draggable={false} className="block h-auto max-h-[min(55dvh,28rem)] w-auto max-w-full" />
      <div
        ref={frame}
        role="group"
        tabIndex={disabled ? -1 : 0}
        aria-label={label}
        aria-describedby={hintId}
        onKeyDown={onKeyDown}
        onPointerDown={begin("move")}
        onPointerMove={move}
        onPointerUp={end}
        onPointerCancel={end}
        style={vars}
        className={cn(
          "absolute top-(--y) left-(--x) h-(--h) w-(--w) touch-none border-2 border-primary-foreground shadow-[0_0_0_100vmax_var(--overlay)] ring-1 ring-primary outline-none focus-visible:ring-2 focus-visible:ring-ring",
          disabled ? "cursor-default" : "cursor-move",
        )}
      >
        {disabled
          ? null
          : CORNERS.map((c) => (
              <span
                key={c.id}
                aria-hidden
                onPointerDown={begin(c.id)}
                onPointerMove={move}
                onPointerUp={end}
                onPointerCancel={end}
                className={cn("absolute flex size-9 touch-none items-center justify-center", c.place, c.cursor)}
              >
                <span className="size-3 bg-primary-foreground ring-1 ring-primary" />
              </span>
            ))}
      </div>
    </div>
  );
}
