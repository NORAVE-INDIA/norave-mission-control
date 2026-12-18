import type { LucideIcon } from "lucide-react";

import { cn } from "@/lib/utils";

/** How a state feels at a glance: good, needs a look, a problem, waiting on someone, or switched off. */
export type Tone = "good" | "look" | "bad" | "wait" | "off";

const TONE: Record<Tone, string> = {
  good: "border-success/40 text-success",
  look: "border-warning/50 text-warning",
  bad: "border-danger/40 text-danger",
  wait: "border-border text-foreground",
  off: "border-border text-muted-foreground",
};

/**
 * A state as an icon, a word and a quiet colour (E10a), so a row is read at a glance. The word always stays, so colour
 * is never the only signal. One look for every state in Mission Control.
 */
export function StateMark({ icon: Icon, tone, children, className }: { icon: LucideIcon; tone: Tone; children: React.ReactNode; className?: string }) {
  return (
    <span className={cn("inline-flex w-fit items-center gap-1.5 border px-2 py-0.5 text-xs whitespace-nowrap", TONE[tone], className)}>
      <Icon aria-hidden className="size-3.5 shrink-0" strokeWidth={1.75} />
      {children}
    </span>
  );
}
