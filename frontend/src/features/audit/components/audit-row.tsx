"use client";

import { ChevronDown } from "lucide-react";
import { memo, useId, useState } from "react";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { formatDateTime } from "@/lib/format";
import { cn } from "@/lib/utils";

import type { AuditItem } from "../api/schemas";
import { describeAudit, hasDetails } from "../lib/sentence";

function Json({ label, value }: { label: string; value: unknown }) {
  return (
    <div className="min-w-0">
      <p className="tracking-label mb-1.5 text-[0.6rem] uppercase text-muted-foreground">{label}</p>
      {value == null ? (
        <p className="text-xs text-muted-foreground">Nothing recorded</p>
      ) : (
        <pre className="max-h-64 overflow-auto border border-border bg-surface p-3 font-mono text-xs leading-relaxed text-foreground">{JSON.stringify(value, null, 2)}</pre>
      )}
    </div>
  );
}

/** One audit entry: when, who, a plain sentence, and the recorded before and after on request. */
export const AuditRow = memo(function AuditRow({ item }: { item: AuditItem }) {
  const [open, setOpen] = useState(false);
  const detailsId = useId();
  const expandable = hasDetails(item);
  const when = new Date(item.created_at);

  return (
    <li className="border-b border-border px-4 py-3.5 last:border-b-0 sm:px-5">
      <div className="grid gap-x-6 gap-y-1 lg:grid-cols-[11rem_12rem_minmax(0,1fr)_auto] lg:items-baseline">
        <time dateTime={item.created_at} className="text-xs text-muted-foreground tabular-nums">
          {Number.isNaN(when.getTime()) ? "Unknown time" : formatDateTime(when)}
        </time>
        <p className="truncate text-sm font-medium text-foreground">{item.actor_label}</p>
        <p className="min-w-0 text-sm text-foreground">
          {describeAudit(item)}
          {item.via ? <span className="text-muted-foreground"> through {item.via}</span> : null}
        </p>
        {expandable ? (
          <button
            type="button"
            aria-expanded={open}
            aria-controls={detailsId}
            onClick={() => setOpen((v) => !v)}
            className="-ml-1 inline-flex min-h-11 w-fit items-center gap-1 px-1 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline lg:min-h-9"
          >
            {open ? "Hide details" : "Show details"}
            <ChevronDown aria-hidden className={cn("size-3.5 transition-transform motion-reduce:transition-none", open && "rotate-180")} strokeWidth={1.5} />
          </button>
        ) : (
          <span aria-hidden className="hidden lg:block" />
        )}
      </div>
      {expandable ? (
        <div id={detailsId} hidden={!open} className="mt-3 grid gap-3 md:grid-cols-2">
          <Json label="Before" value={item.before} />
          <Json label="After" value={item.after} />
          {item.ip ? <p className="text-xs text-muted-foreground md:col-span-2">From {item.ip}</p> : null}
        </div>
      ) : null}
    </li>
  );
});

/** Loading state that mirrors the list: a time, a name and a sentence of varied width. */
export function AuditListSkeleton({ rows = 8 }: { rows?: number }) {
  return (
    <div aria-busy aria-label="Loading">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex flex-col gap-2 border-b border-border px-4 py-4 last:border-b-0 sm:px-5 lg:flex-row lg:gap-6">
          <Skeleton className="h-3 w-32 lg:w-44" />
          <Skeleton className="h-3 w-28 lg:w-48" />
          <div className="lg:flex-1">
            <Skeleton className={cn("h-3", skeletonWidth(i))} />
          </div>
        </div>
      ))}
    </div>
  );
}
