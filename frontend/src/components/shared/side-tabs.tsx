"use client";

import { Mars, Venus } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import Link from "next/link";
import { useId } from "react";

import { cn } from "@/lib/utils";

/** The two sides of the store. */
export type Side = "men" | "women";

const SIDES = [
  { id: "men", label: "Men", icon: Mars },
  { id: "women", label: "Women", icon: Venus },
] as const;

type Props = {
  /** What is split between the two sides, read out by screen readers. */
  label: string;
  side: Side;
  /** Where each side is: they are links, so the address, Back and the unsaved changes question all work. */
  hrefs: Record<Side, string>;
  /** Stay where the page is scrolled to, for two lists on one screen. */
  keepScroll?: boolean;
  className?: string;
};

/** Men and Women, for a screen that keeps one list for each side of the store. A line slides under the open one. */
export function SideTabs({ label, side, hrefs, keepScroll = false, className }: Props) {
  const id = useId();
  const still = useReducedMotion() ?? false;
  return (
    <nav aria-label={label} className={cn("flex w-full gap-1 border-b border-border", className)}>
      {SIDES.map(({ id: s, label: name, icon: Icon }) => {
        const on = s === side;
        return (
          <Link
            key={s}
            href={hrefs[s]}
            scroll={!keepScroll}
            aria-current={on ? "page" : undefined}
            className={cn(
              "relative inline-flex h-11 items-center gap-2 px-4 text-sm font-medium outline-none transition-colors duration-(--duration-fast) focus-visible:ring-3 focus-visible:ring-ring/50",
              on ? "text-foreground" : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Icon aria-hidden strokeWidth={1.5} className="size-4" />
            {name}
            {on ? <motion.span layoutId={`${id}-on`} aria-hidden className="absolute inset-x-0 -bottom-px h-0.5 bg-foreground" transition={still ? { duration: 0 } : { type: "spring", duration: 0.28, bounce: 0 }} /> : null}
          </Link>
        );
      })}
    </nav>
  );
}
