"use client";

import { ChevronDown, ChevronUp } from "lucide-react";
import { useState } from "react";

import { cn } from "@/lib/utils";

import type { DiffChange, DiffImage } from "@/features/publish/api/schemas";
import { imageChanges, listChanges, listItems, shortText, textOf } from "@/features/publish/lib/diff";

const LONG = 300;

function Side({ label, tone, children }: { label: string; tone: "before" | "after"; children: React.ReactNode }) {
  return (
    <div className={cn("min-w-0 border px-3 py-2 text-sm", tone === "before" ? "border-border text-muted-foreground" : "border-border bg-surface text-foreground")}>
      <p className="tracking-label mb-1 text-[0.62rem] uppercase text-muted-foreground">{label}</p>
      {children}
    </div>
  );
}

function Words({ value, removed }: { value: string; removed?: boolean }) {
  const [open, setOpen] = useState(false);
  if (value === "") return <span className="text-muted-foreground italic">Empty</span>;
  const long = value.length > LONG;
  const shown = long && !open ? shortText(value, LONG) : value;
  return (
    <>
      <span className={cn("break-words whitespace-pre-wrap", removed && "line-through decoration-danger")}>{shown}</span>
      {long ? (
        <button type="button" onClick={() => setOpen((o) => !o)} aria-expanded={open} className="mt-1 flex min-h-8 items-center gap-1 text-xs text-foreground underline underline-offset-4">
          {open ? "Show less" : "Show all"}
          {open ? <ChevronUp aria-hidden className="size-3.5" strokeWidth={1.5} /> : <ChevronDown aria-hidden className="size-3.5" strokeWidth={1.5} />}
        </button>
      ) : null}
    </>
  );
}

function Thumb({ image, tag }: { image: DiffImage; tag: string }) {
  const src = image.thumb_url;
  const alt = image.alt_text ?? "";
  return (
    <li className="flex w-24 flex-col gap-1">
      <div className="aspect-square overflow-hidden bg-surface-strong ring-1 ring-border">
        {src ? (
          // Served from the media bucket, already resized.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={src} alt="" width={160} height={160} loading="lazy" decoding="async" className="size-full object-cover" />
        ) : null}
      </div>
      <span className="text-xs font-medium text-foreground">{tag}</span>
      {alt ? <span className="line-clamp-2 text-xs text-muted-foreground">{alt}</span> : null}
    </li>
  );
}

function Images({ change }: { change: DiffChange }) {
  const { added, removed, moved } = imageChanges(change);
  return (
    <ul aria-label={change.label} className="flex flex-wrap gap-3">
      {added.map((i) => <Thumb key={`a${i.asset_id}`} image={i} tag="Added" />)}
      {removed.map((i) => <Thumb key={`r${i.asset_id}`} image={i} tag="Removed" />)}
      {moved.map((i) => <Thumb key={`m${i.asset_id}`} image={i} tag="Moved" />)}
    </ul>
  );
}

function Row({ change }: { change: DiffChange }) {
  if (change.kind === "image") {
    return (
      <li className="grid gap-2 py-3">
        <h3 className="text-sm font-medium text-foreground">{change.label}</h3>
        <Images change={change} />
      </li>
    );
  }
  if (change.kind === "list") {
    const { added, removed } = listChanges(change.before, change.after);
    const reordered = added.length === 0 && removed.length === 0;
    // Items kept as lines (pages, menu links) read best one a line; short items (sizes) on one line.
    const sep = typeof change.before === "string" || typeof change.after === "string" ? "\n" : ", ";
    return (
      <li className="grid gap-2 py-3">
        <h3 className="text-sm font-medium text-foreground">{change.label}</h3>
        <div className={cn("grid gap-2", (reordered || (added.length > 0 && removed.length > 0)) && "md:grid-cols-2")}>
          {reordered ? (
            <>
              <Side label="Old order" tone="before">
                <Words value={listItems(change.before).join(sep)} />
              </Side>
              <Side label="New order" tone="after">
                <Words value={listItems(change.after).join(sep)} />
              </Side>
            </>
          ) : (
            <>
              {/* Only the side that changed, so an empty box never shows. */}
              {removed.length > 0 && (
                <Side label="Removed" tone="before">
                  <Words value={removed.join(sep)} removed />
                </Side>
              )}
              {added.length > 0 && (
                <Side label="Added" tone="after">
                  <Words value={added.join(sep)} />
                </Side>
              )}
            </>
          )}
        </div>
      </li>
    );
  }
  const before = textOf(change.before);
  const after = textOf(change.after);
  return (
    <li className="grid gap-2 py-3">
      <h3 className="text-sm font-medium text-foreground">{change.label}</h3>
      <div className="grid gap-2 md:grid-cols-2">
        <Side label="Before (removed)" tone="before">
          <Words value={before} removed />
        </Side>
        <Side label="After (added)" tone="after">
          <Words value={after} />
        </Side>
      </div>
    </li>
  );
}

type Props = { changes: readonly DiffChange[]; unchangedCount: number; className?: string };

/**
 * Before and after for each changed field: side by side on desktop, stacked on a phone.
 * Removed text is struck through and labelled "removed", added text sits in a tinted box labelled "added".
 * A list shows only the items it lost and gained, or its old and new order when only the order changed.
 */
export function DiffView({ changes, unchangedCount, className }: Props) {
  return (
    <div className={className}>
      {changes.length === 0 ? (
        <p className="py-6 text-center text-sm text-muted-foreground">No differences.</p>
      ) : (
        <ul className="divide-y divide-border">
          {changes.map((c) => (
            <Row key={c.field} change={c} />
          ))}
        </ul>
      )}
      {unchangedCount > 0 ? (
        <details className="border-t border-border py-2 text-xs text-muted-foreground">
          <summary className="min-h-8 cursor-pointer py-1">{unchangedCount} {unchangedCount === 1 ? "field" : "fields"} unchanged</summary>
          <p className="py-1">These are the same on both sides, so they are not listed.</p>
        </details>
      ) : null}
    </div>
  );
}
