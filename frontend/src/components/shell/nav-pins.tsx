"use client";

import { motion, useReducedMotion, type TargetAndTransition } from "motion/react";

import { SidebarMenuAction } from "@/components/ui/sidebar";
import { cn } from "@/lib/utils";

/**
 * Pinned pages: the pin beside a menu item. Adapted from chatcn's Pin drop (21st.dev), rebuilt with Motion. Unpinned it
 * stands straight, an outline that shows on hover or focus on a computer; pinning tips it over into a lean with a small
 * press as it fills, while the row travels up to Pinned; unpinning stands it back up. On a phone (no hover) only the open
 * page and pinned items show it, so a tap at a row's edge never pins by accident.
 */

const EASE_OUT = [0.23, 1, 0.32, 1] as const;
/** A pinned pin leans, as a pin pushed into a board does; an unpinned one stands straight (owner, 5 Dec 2026). */
const LEAN = 35;
const rest = (pinned: boolean) => ({ x: 0, y: 0, rotate: pinned ? LEAN : 0, scaleX: 1, scaleY: 1, opacity: 1 });
/** Pinning: the straight pin tips over into its lean with a small press, while the row travels up to Pinned. */
const TIP: TargetAndTransition = {
  rotate: [0, LEAN + 10, LEAN],
  y: [0, 1.5, 0],
  scaleX: [1, 1.06, 1],
  scaleY: [1, 0.88, 1],
  transition: { duration: 0.38, times: [0, 0.6, 1], ease: EASE_OUT },
};
/** Unpinning: it stands back up as the row goes home. */
const STRAIGHTEN: TargetAndTransition = { rotate: [LEAN, -6, 0], transition: { duration: 0.32, times: [0, 0.65, 1], ease: EASE_OUT } };

/** Hidden until the row is hovered or focused, on devices that hover; never in the way of a tap. */
const UNTIL_HOVER =
  "[@media(hover:hover)]:pointer-events-none [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover/menu-item:pointer-events-auto [@media(hover:hover)]:group-hover/menu-item:opacity-100 [@media(hover:hover)]:group-focus-within/menu-item:pointer-events-auto [@media(hover:hover)]:group-focus-within/menu-item:opacity-100";

type Props = {
  title: string;
  href: string;
  pinned: boolean;
  /** The page open now: on a phone its pin shows, so the page you are on can be pinned. */
  lit: boolean;
  /** Eight are pinned: this one cannot be added, and says why when tapped. */
  full: boolean;
  /** Plays the drop ("in") or the pluck ("out") once, for the item just pinned or unpinned. */
  play?: "in" | "out";
  onToggle: () => void;
};

export function PinButton({ title, href, pinned, lit, full, play, onToggle }: Props) {
  const reduce = useReducedMotion();
  const refused = full && !pinned;
  return (
    <SidebarMenuAction
      type="button"
      data-pin={href}
      aria-label={`Pin ${title}`}
      aria-pressed={pinned}
      aria-disabled={refused || undefined}
      title={refused ? "Eight pinned already. Unpin one first." : undefined}
      onClick={onToggle}
      className={cn(
        // Centred on the taller rows, 44 points to tap on a phone.
        "top-1/2 size-7 -translate-y-1/2 peer-data-[size=default]/menu-button:top-1/2 text-muted-foreground after:-inset-2 hover:text-foreground md:after:inset-0",
        pinned ? "text-foreground" : cn(UNTIL_HOVER, !lit && "[@media(hover:none)]:hidden"),
        refused && "cursor-not-allowed",
      )}
    >
      <motion.svg
        aria-hidden
        viewBox="0 0 24 24"
        className="size-4 overflow-visible"
        style={{ transformOrigin: "50% 100%" }}
        fill="none"
        stroke="currentColor"
        strokeWidth={1.6}
        strokeLinecap="round"
        strokeLinejoin="round"
        animate={reduce || !play ? rest(pinned) : play === "in" ? TIP : STRAIGHTEN}
      >
        <path d="M9 3.5h6l-1 6 3.5 3v2H6.5v-2l3.5-3z" className={cn("transition-[fill] duration-200", pinned ? "fill-current" : "fill-transparent")} />
        <path d="M12 14.5V21" />
      </motion.svg>
    </SidebarMenuAction>
  );
}
