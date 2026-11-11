"use client";

import { Monitor, Moon, Sun, type LucideIcon } from "lucide-react";
import { useSyncExternalStore } from "react";

import { cn } from "@/lib/utils";
import type { ThemePreference } from "@/lib/theme/theme";
import { getThemePreference, setThemePreference, subscribeTheme } from "@/lib/theme/theme-store";

const OPTIONS: { value: ThemePreference; label: string; Icon: LucideIcon }[] = [
  { value: "light", label: "Light", Icon: Sun },
  { value: "dark", label: "Dark", Icon: Moon },
  { value: "system", label: "Device", Icon: Monitor },
];

type ThemeSwitchProps = {
  /** Show the words next to the icons (used in the mobile menu). */
  withLabels?: boolean;
  /** Fill the available width with three equal buttons. */
  stretch?: boolean;
  className?: string;
};

/**
 * Light, Dark or Device. Saved in a cookie and applied at once; "Device"
 * follows the phone or computer setting and changes when it changes.
 */
export function ThemeSwitch({ withLabels = false, stretch = false, className }: ThemeSwitchProps) {
  const current = useSyncExternalStore(subscribeTheme, getThemePreference, () => "system" as const);

  return (
    <div
      role="radiogroup"
      aria-label="Theme"
      className={cn(stretch ? "grid w-full grid-cols-3" : "inline-flex items-center", "border border-border p-0.5", className)}
    >
      {OPTIONS.map(({ value, label, Icon }) => {
        const active = current === value;
        return (
          <button
            key={value}
            type="button"
            role="radio"
            aria-checked={active}
            aria-label={withLabels ? undefined : label}
            title={label}
            onClick={() => setThemePreference(value)}
            className={cn(
              "tracking-label inline-flex min-h-11 min-w-11 items-center justify-center gap-2 px-3 text-xs whitespace-nowrap uppercase",
              "transition-colors duration-(--duration-fast) ease-(--ease-soft)",
              "outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
              active ? "bg-primary text-primary-foreground" : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Icon aria-hidden className="size-4" strokeWidth={1.5} />
            {withLabels ? <span>{label}</span> : null}
          </button>
        );
      })}
    </div>
  );
}
