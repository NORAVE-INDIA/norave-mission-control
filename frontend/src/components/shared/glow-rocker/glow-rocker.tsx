"use client";

// Glow Rocker by Louis Studios, from 21st.dev (https://21st.dev/@louisstudios/components/glow-rocker).
// A raymarched 3D rocker switch: the plate tips on its hinge and the scene flips
// from daylight to night, with light spilling from under the lifted edge.

import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { cn } from "@/lib/utils";

import { createEngine, type Engine, type Live } from "./engine";

export { prewarmRocker } from "./engine";
import type { GlowRockerView, RockerIcon } from "./scene";

export type { GlowRockerView, RockerIcon };

export interface GlowRockerProps {
  /** Controlled state. `true` is the lit, dark scene. Leave undefined to let the rocker keep its own state. */
  checked?: boolean;
  /** Starting state when the rocker is uncontrolled. */
  defaultChecked?: boolean;
  /** Called with the new state on click, Space or Enter. */
  onChange?: (checked: boolean) => void;
  /** Camera: `iso` three-quarter view, `close` macro on the OFF end, `top` straight down. Changes glide. */
  view?: GlowRockerView;
  /** Replays the built-in film on a loop. Stops at the first user toggle. */
  autoplay?: boolean;
  /** Any CSS colour for the side wall and the light under the lifted edge. Pass values read from tokens. */
  glowColor: string;
  /** Surface colour of the floor and plate in the light (unchecked) scene. */
  lightColor: string;
  /** Surface colour of the floor and plate in the dark (checked) scene. */
  darkColor: string;
  /** Colour of the lit labels and the lit dots. */
  labelColor: string;
  /** Text on the half that is pressed down when the rocker is on. */
  onLabel?: string;
  /** Text on the half that is pressed down when the rocker is off. */
  offLabel?: string;
  /** A sun or moon drawn in the middle of the OFF half instead of `offLabel`. */
  offIcon?: RockerIcon;
  /** A sun or moon drawn in the middle of the ON half instead of `onLabel`. */
  onIcon?: RockerIcon;
  /** Small label at the far end of the dotted line. */
  topLabel?: string;
  /** Small label at the near end of the dotted line. */
  bottomLabel?: string;
  /** Font family stack used for all four labels (canvas text, so real family names, not var()). */
  font?: string;
  /** Letter spacing of the labels, for example "0.22em". */
  tracking?: string;
  /** Number of dots in the dotted line. */
  dots?: number;
  /** Length of one interactive rock in milliseconds. */
  duration?: number;
  /** How many degrees the camera may orbit while the pointer moves over the scene. 0 turns it off. */
  orbit?: number;
  /** Accessible name of the switch. */
  ariaLabel?: string;
  /** Called once the first frame is on the canvas, so the page can reveal it. */
  onReady?: () => void;
  /** Class for the root element. The root fills its parent. */
  className?: string;
}

export function GlowRocker({
  checked,
  defaultChecked = false,
  onChange,
  view = "iso",
  autoplay = false,
  glowColor,
  lightColor,
  darkColor,
  labelColor,
  onLabel = "ON",
  offLabel = "OFF",
  offIcon,
  onIcon,
  topLabel = "",
  bottomLabel = "",
  font = "ui-sans-serif, system-ui, sans-serif",
  tracking = "0px",
  dots = 19,
  duration = 720,
  orbit = 4,
  ariaLabel = "Switch",
  onReady,
  className,
}: GlowRockerProps) {
  const rootRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const engineRef = useRef<Engine | null>(null);
  const [inner, setInner] = useState(defaultChecked);
  const [mode, setMode] = useState<"gl" | "2d">("gl");
  const [epoch, setEpoch] = useState(0);
  const on = checked === undefined ? inner : checked;

  const labelKey = [offLabel, onLabel, offIcon, onIcon, topLabel, bottomLabel, font, tracking].join("\u0001");
  const live = useRef<Live | null>(null);
  const onRef = useRef(on);
  const readyRef = useRef(onReady);
  const prevLabelKey = useRef(labelKey);

  // the running scene reads the latest props from here; kept in step after every render
  useLayoutEffect(() => {
    live.current = {
      view,
      autoplay,
      glowColor,
      lightColor,
      darkColor,
      labelColor,
      labels: [offLabel, onLabel, topLabel, bottomLabel],
      icons: [offIcon ?? null, onIcon ?? null, null, null],
      font,
      tracking,
      dots: Math.max(2, Math.min(60, Math.round(dots))),
      duration: Math.max(60, duration),
      orbit,
    };
    onRef.current = on;
    readyRef.current = onReady;
  });

  useEffect(() => {
    const root = rootRef.current;
    const canvas = canvasRef.current;
    if (!root || !canvas || !live.current) return;
    const engine = createEngine({
      root,
      canvas,
      mode,
      live: live as { current: Live },
      initialOn: onRef.current,
      onNeed2d: () => setMode("2d"),
      onRestored: () => setEpoch((n) => n + 1),
      onReady: () => readyRef.current?.(),
    });
    engineRef.current = engine;
    return () => {
      engine?.dispose();
      engineRef.current = null;
    };
  }, [mode, epoch]);

  // props to the running scene
  useEffect(() => {
    const changed = prevLabelKey.current !== labelKey;
    prevLabelKey.current = labelKey;
    engineRef.current?.refresh(changed);
  });

  useEffect(() => {
    const e = engineRef.current;
    if (!e || autoplay) return;
    e.aim(on);
  }, [on, autoplay]);

  const toggle = () => {
    const e = engineRef.current;
    let next = !on;
    if (e && autoplay) {
      // the first press takes over from the film, starting from what is on screen
      next = !e.shown();
      e.takeOver();
    }
    if (checked === undefined) setInner(next);
    onChange?.(next);
    e?.aim(next);
  };

  const onKeyDown = (ev: React.KeyboardEvent<HTMLDivElement>) => {
    if (ev.key === " " || ev.key === "Enter") {
      ev.preventDefault();
      toggle();
    }
  };
  const onPointerMove = (ev: React.PointerEvent<HTMLDivElement>) => {
    if (ev.pointerType === "touch") return;
    const r = ev.currentTarget.getBoundingClientRect();
    engineRef.current?.orbitTo(((ev.clientX - r.left) / r.width) * 2 - 1, ((ev.clientY - r.top) / r.height) * 2 - 1);
  };
  const onPointerLeave = () => engineRef.current?.orbitTo(0, 0);

  return (
    <div
      ref={rootRef}
      role="switch"
      aria-checked={on}
      aria-label={ariaLabel}
      tabIndex={0}
      onClick={toggle}
      onKeyDown={onKeyDown}
      onPointerMove={onPointerMove}
      onPointerLeave={onPointerLeave}
      className={cn(
        "relative size-full cursor-pointer touch-manipulation overflow-hidden select-none [-webkit-tap-highlight-color:transparent]",
        "outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
        className,
      )}
    >
      <canvas key={mode + epoch} ref={canvasRef} aria-hidden="true" className="pointer-events-none absolute inset-0 block size-full" />
    </div>
  );
}
