"use client";

import { Popover } from "@base-ui/react/popover";
import { Monitor, Moon, Sun, type LucideIcon } from "lucide-react";
import { useEffect, useRef, useState, useSyncExternalStore } from "react";

import { dropdownSurface } from "@/components/shared/dropdown/surface";
import { GlowRocker } from "@/components/shared/glow-rocker/glow-rocker";
import { cn } from "@/lib/utils";
import type { ResolvedTheme, ThemePreference } from "@/lib/theme/theme";
import { getResolvedTheme, getThemePreference, setThemePreference, subscribeResolvedTheme, subscribeTheme } from "@/lib/theme/theme-store";

const LABELS: Record<ThemePreference, { label: string; Icon: LucideIcon }> = {
  light: { label: "Light", Icon: Sun },
  dark: { label: "Dark", Icon: Moon },
  system: { label: "Device", Icon: Monitor },
};

/** How long the rocker takes to tip. The page changes theme as it lands. */
const ROCK_MS = 620;

type ThemeSwitchProps = {
  /** Show the word "Theme" and the current choice next to the icon (used in menus). */
  withLabels?: boolean;
  /** Fill the available width. */
  stretch?: boolean;
  /** Which side of the button the switch opens on. It flips when there is no room. */
  side?: "top" | "bottom";
  align?: "start" | "center" | "end";
  className?: string;
};

function usePreference(): ThemePreference {
  return useSyncExternalStore(subscribeTheme, getThemePreference, () => "system" as const);
}

function useResolvedTheme(): ResolvedTheme {
  return useSyncExternalStore(subscribeResolvedTheme, getResolvedTheme, () => "light" as const);
}

/**
 * The theme button. It opens a small switch: rock it for Light or Dark, or let
 * the theme follow the phone or computer. Saved in a cookie and applied at once.
 */
export function ThemeSwitch({ withLabels = false, stretch = false, side = "bottom", align = "end", className }: ThemeSwitchProps) {
  const pref = usePreference();
  const { label, Icon } = LABELS[pref];

  return (
    <Popover.Root>
      <Popover.Trigger
        aria-label={`Theme: ${label}. Change theme`}
        title="Change theme"
        className={cn(
          "inline-flex min-h-11 items-center gap-2 border border-border text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset data-popup-open:text-foreground",
          "transition-colors duration-(--duration-fast) ease-(--ease-soft)",
          withLabels ? "px-3" : "min-w-11 justify-center",
          stretch && "w-full",
          className,
        )}
      >
        <Icon aria-hidden className="size-4 shrink-0" strokeWidth={1.5} />
        {withLabels ? (
          <>
            <span className="tracking-label text-xs uppercase">Theme</span>
            <span className="ml-auto text-sm text-foreground">{label}</span>
          </>
        ) : null}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner side={side} align={align} sideOffset={8} collisionPadding={16} className="z-50">
          <Popover.Popup className={cn(dropdownSurface, "w-64 overflow-hidden p-0")}>
            <ThemePanel />
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  );
}

type RockerLook = { glow: string; day: string; night: string; label: string; font: string; tracking: string };

/** Reads the scene colours and the brand serif (the wordmark font) from the element's styles. */
function readLook(el: HTMLElement): RockerLook {
  const s = getComputedStyle(el);
  const v = (name: string) => s.getPropertyValue(name).trim();
  return { glow: v("--rocker-glow"), day: v("--rocker-day"), night: v("--rocker-night"), label: v("--rocker-label"), font: s.fontFamily, tracking: v("--tracking-label") };
}

/** The inside of the switch: mounted only while it is open, so the 3D scene runs only then. */
function ThemePanel() {
  const pref = usePreference();
  const resolved = useResolvedTheme();
  const sceneRef = useRef<HTMLDivElement>(null);
  const [look, setLook] = useState<RockerLook | null>(null);
  // the choice waiting for the rocker to land; applied at once if the switch closes first
  const [pending, setPending] = useState<ThemePreference | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const waiting = useRef<ThemePreference | null>(null);

  useEffect(() => {
    if (sceneRef.current) setLook(readLook(sceneRef.current));
    return () => {
      if (timer.current) clearTimeout(timer.current);
      if (waiting.current) setThemePreference(waiting.current);
    };
  }, []);

  const apply = (next: ThemePreference, delay: number) => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    waiting.current = null;
    if (delay <= 0) {
      setPending(null);
      setThemePreference(next);
      return;
    }
    setPending(next);
    waiting.current = next;
    timer.current = setTimeout(() => {
      timer.current = null;
      waiting.current = null;
      setPending(null);
      setThemePreference(next);
    }, delay);
  };

  const still = typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;
  const shownDark = pending ? pending === "dark" : resolved === "dark";
  const choice = pending ?? pref;
  const status = choice === "system" ? `Device (${resolved === "dark" ? "Dark" : "Light"})` : LABELS[choice].label;

  return (
    <div className="font-sans">
      <Popover.Title className="sr-only">Theme</Popover.Title>
      {/* font-display: any word drawn on the rocker uses the brand serif, never a font of its own */}
      <div ref={sceneRef} className={cn("h-68 w-full font-display", shownDark ? "bg-(--rocker-night)" : "bg-(--rocker-day)")}>
        {look ? (
          <GlowRocker
            checked={shownDark}
            onChange={(dark) => apply(dark ? "dark" : "light", still ? 0 : ROCK_MS)}
            ariaLabel="Dark theme"
            offIcon="sun"
            onIcon="moon"
            glowColor={look.glow}
            lightColor={look.day}
            darkColor={look.night}
            labelColor={look.label}
            font={look.font}
            tracking={look.tracking}
            duration={ROCK_MS}
          />
        ) : null}
      </div>
      <div className="flex items-center justify-between gap-3 border-t border-border px-3 py-2">
        <p aria-live="polite" className="min-w-0 truncate text-xs text-muted-foreground">
          {status}
        </p>
        <button
          type="button"
          aria-pressed={choice === "system"}
          onClick={() => apply("system", 0)}
          className={cn(
            "tracking-label inline-flex min-h-11 shrink-0 items-center gap-1.5 px-2 text-[0.65rem] uppercase outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset sm:min-h-9",
            choice === "system" ? "text-foreground" : "text-muted-foreground hover:text-foreground",
          )}
        >
          <Monitor aria-hidden className="size-3.5" strokeWidth={1.5} />
          Match device
        </button>
      </div>
    </div>
  );
}
