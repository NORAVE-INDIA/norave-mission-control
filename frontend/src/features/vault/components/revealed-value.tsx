"use client";

import { EyeOff } from "lucide-react";

import { CopyButton } from "@/components/shared/copy-button";
import { Button } from "@/components/ui/button";

import type { Revealed } from "../api/schemas";
import { useCountdown } from "../lib/use-countdown";

export const REVEAL_SECONDS = 30;

type Props = {
  revealed: Revealed;
  /** Called when the time is up, or when the person hides it. The caller then drops the value. */
  onHide: () => void;
  seconds?: number;
};

/**
 * The value in a monospace box with Copy and a visible countdown. It hides itself when the time is up.
 * Mount it only while the value is on screen: it starts counting when it appears and its timer
 * is cleared when it goes away.
 */
export function RevealedValue({ revealed, onHide, seconds = REVEAL_SECONDS }: Props) {
  const left = useCountdown(seconds, onHide);
  const notes = revealed.notes?.trim() ? revealed.notes : null;
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <span className="text-xs text-muted-foreground">Value</span>
        <code
          data-testid="revealed-value"
          className="max-h-48 overflow-y-auto border border-border bg-surface px-3 py-3 font-mono text-sm leading-relaxed break-all whitespace-pre-wrap text-foreground select-all"
        >
          {revealed.value}
        </code>
      </div>
      {notes ? (
        <div className="flex flex-col gap-2">
          <span className="text-xs text-muted-foreground">Notes</span>
          <p className="max-h-32 overflow-y-auto text-sm break-words whitespace-pre-wrap text-foreground">{notes}</p>
        </div>
      ) : null}
      <div className="flex flex-col gap-2">
        <div className="flex items-center justify-between gap-3 text-xs text-muted-foreground">
          <span data-testid="reveal-countdown" className="tabular-nums">
            {`Hides in ${left} ${left === 1 ? "second" : "seconds"}`}
          </span>
          <span>It is never kept in this browser.</span>
        </div>
        <div aria-hidden className="h-0.5 w-full bg-surface-strong">
          <div
            className="h-full origin-left bg-foreground transition-transform duration-1000 ease-linear motion-reduce:transition-none"
            style={{ transform: `scaleX(${left / seconds})` }}
          />
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <CopyButton value={revealed.value} className="h-11 px-3 sm:h-9" />
        <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" onClick={onHide}>
          <EyeOff aria-hidden strokeWidth={1.5} />
          Hide now
        </Button>
      </div>
    </div>
  );
}
