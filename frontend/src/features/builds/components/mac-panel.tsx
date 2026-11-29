"use client";

import { motion, useReducedMotion } from "motion/react";

import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import { useMacStats } from "../api/hooks";

// Past this the bar turns red: the Mac is struggling, or the disk is nearly full.
const HIGH = 85;

function Meter({ label, percent, note }: { label: string; percent: number; note: string }) {
  const still = useReducedMotion();
  const p = Math.min(100, Math.max(0, percent));
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-baseline justify-between gap-3">
        <span className="tracking-label text-[0.6rem] uppercase text-muted-foreground">{label}</span>
        <span className={cn("text-xs tabular-nums", p >= HIGH ? "text-danger" : "text-foreground")}>{note}</span>
      </div>
      <div role="meter" aria-label={label} aria-valuenow={p} aria-valuemin={0} aria-valuemax={100} className="h-1 overflow-hidden bg-surface-strong">
        <motion.div
          className={cn("h-full origin-left", p >= HIGH ? "bg-danger" : "bg-foreground")}
          initial={false}
          animate={{ scaleX: p / 100 }}
          transition={still ? { duration: 0 } : { duration: 0.6, ease: [0.23, 1, 0.32, 1] }}
        />
      </div>
    </div>
  );
}

/** The team Mac's CPU, memory and disk, live, so a slow build can be told from a busy Mac. */
export function MacPanel() {
  const { data, isError } = useMacStats();
  const memory = data?.memoryUsed != null ? Math.round((100 * data.memoryUsed) / data.memoryTotal) : null;
  const disk = data ? Math.round(100 - (100 * data.diskFree) / data.diskTotal) : 0;
  return (
    <section className="border border-border">
      <h2 className="tracking-label border-b border-border px-4 py-3 text-[0.6rem] uppercase text-muted-foreground">This Mac</h2>
      <div className="flex flex-col gap-4 px-4 py-4">
        {isError && !data ? (
          <p className="text-xs text-muted-foreground">The Mac&apos;s numbers could not be read.</p>
        ) : !data ? (
          [0, 1, 2].map((i) => <Skeleton key={i} className="h-6 w-full" />)
        ) : (
          <>
            <Meter label="CPU" percent={data.cpu} note={`${data.cpu}% busy`} />
            {memory !== null ? <Meter label="Memory" percent={memory} note={`${memory}% in use`} /> : null}
            <Meter label="Disk" percent={disk} note={`${disk}% full`} />
          </>
        )}
      </div>
    </section>
  );
}
