"use client";

import { AlarmClock, CalendarClock, CalendarPlus, CircleX, DoorOpen, Hammer, Lock, PackageCheck, Truck, type LucideIcon } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";

import { StateMark, type Tone } from "@/components/shared/state-mark";

import { duration, ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import type { Batch, BatchState } from "../api/schemas";
import { areReserved, clockText, dayLabel, reservedText, stateLabel } from "../lib/batch";

// Open and ready are the good moments; closed and being made wait on the maker; the rest are quiet (E10e).
const STATE_LOOK: Record<BatchState, { icon: LucideIcon; tone: Tone }> = {
  planned: { icon: CalendarPlus, tone: "off" },
  open: { icon: DoorOpen, tone: "good" },
  closed: { icon: Lock, tone: "wait" },
  being_made: { icon: Hammer, tone: "wait" },
  ready: { icon: PackageCheck, tone: "good" },
  dispatched: { icon: Truck, tone: "off" },
  called_off: { icon: CircleX, tone: "off" },
};

/** A batch's state as a mark: its icon and words in a quiet colour. */
export function BatchStateBadge({ state, className }: { state: BatchState; className?: string }) {
  return (
    <StateMark icon={STATE_LOOK[state].icon} tone={STATE_LOOK[state].tone} className={cn("shrink-0", state === "called_off" && "line-through", className)}>
      {stateLabel(state)}
    </StateMark>
  );
}

/** How many are reserved, on a thin bar with the go ahead mark, and in words. */
/** `still` draws the bar at once, for long lists where every bar growing together is noise. */
export function ReservedBar({ batch: b, className, still: quiet }: { batch: Pick<Batch, "held" | "pieces" | "go_ahead">; className?: string; still?: boolean }) {
  const still = useReducedMotion() || quiet;
  const filled = b.pieces > 0 ? Math.min(1, b.held / b.pieces) : 0;
  return (
    <div className={cn("flex min-w-32 flex-col gap-1.5", className)}>
      <div
        role="meter"
        aria-label={`${reservedText(b.held, b.pieces)}. Made once ${areReserved(b.go_ahead)}.`}
        aria-valuemin={0}
        aria-valuemax={b.pieces}
        aria-valuenow={b.held}
        className="relative h-1 w-full rounded-full bg-muted"
      >
        <motion.div
          className="absolute inset-0 origin-left rounded-full bg-foreground"
          initial={{ scaleX: still ? filled : 0 }}
          animate={{ scaleX: filled }}
          transition={{ duration: still ? 0 : duration.base, ease }}
        />
        <motion.span aria-hidden className="absolute -top-0.5 h-2 w-px bg-foreground" initial={false} animate={{ left: `${Math.min(100, (b.go_ahead / Math.max(1, b.pieces)) * 100)}%` }} transition={{ duration: 0 }} />
      </div>
      <span className="text-sm text-foreground tabular-nums">{reservedText(b.held, b.pieces)}</span>
    </div>
  );
}

/** The dispatch date with the days left. Red, with the words, from 3 days away until dispatched. */
export function DispatchClock({ batch: b }: { batch: Pick<Batch, "dispatch_by" | "days_to_dispatch" | "clock_red" | "state" | "first_dispatch_by"> }) {
  return (
    <span className="flex flex-col">
      <span className="text-sm text-foreground">
        {dayLabel(b.dispatch_by)}
        {b.first_dispatch_by ? <span className="ml-2 text-xs text-muted-foreground">New date</span> : null}
      </span>
      <span className={cn("inline-flex items-center gap-1.5 text-sm tabular-nums", b.clock_red ? "font-medium text-danger" : "text-muted-foreground")}>
        {b.clock_red ? <AlarmClock aria-hidden className="size-4 shrink-0" strokeWidth={1.75} /> : <CalendarClock aria-hidden className="size-4 shrink-0" strokeWidth={1.5} />}
        {clockText(b.days_to_dispatch, b.state)}
      </span>
    </span>
  );
}
