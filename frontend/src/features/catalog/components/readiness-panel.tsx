"use client";

import { AlertTriangle, CheckCircle2, ChevronDown } from "lucide-react";
import { useId, useState } from "react";

import { cn } from "@/lib/utils";

import type { ReadinessItem } from "../api/schemas";
import { jumpToSection } from "../lib/use-active-section";
import { sectionAnchor, sectionFor, splitReadiness } from "../lib/readiness";

function Item({ item, warning }: { item: ReadinessItem; warning?: boolean }) {
  const section = sectionFor(item);
  return (
    <li>
      <a
        href={`#${sectionAnchor(section)}`}
        onClick={(e) => {
          e.preventDefault();
          jumpToSection(section);
        }}
        className={cn("flex min-h-11 items-start gap-2 py-2 text-sm underline-offset-4 hover:underline focus-visible:underline sm:min-h-8 sm:py-1", warning ? "text-muted-foreground" : "font-medium text-foreground")}
      >
        <AlertTriangle aria-hidden strokeWidth={1.5} className={cn("mt-0.5 size-4 shrink-0", warning ? "text-muted-foreground" : "text-danger")} />
        <span>{item.message}</span>
      </a>
    </li>
  );
}

/** What is still missing before this can be published. Each line jumps to the place that fixes it. */
export function ReadinessPanel({ items }: { items: readonly ReadinessItem[] }) {
  const [open, setOpen] = useState(true);
  const id = useId();
  const { required, warnings } = splitReadiness(items);
  const ready = required.length === 0;
  const summary = ready ? (warnings.length ? `Ready, with ${warnings.length} ${warnings.length === 1 ? "note" : "notes"}` : "Ready to publish") : `${required.length} to do before publishing`;
  return (
    <div className="border border-border">
      <button type="button" aria-expanded={open} aria-controls={id} onClick={() => setOpen((o) => !o)} className="flex min-h-11 w-full items-center justify-between gap-3 px-4 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring">
        <span className="flex items-center gap-2 text-sm font-medium text-foreground">
          {ready ? <CheckCircle2 aria-hidden strokeWidth={1.5} className="size-4 text-success" /> : <AlertTriangle aria-hidden strokeWidth={1.5} className="size-4 text-danger" />}
          Readiness: {summary}
        </span>
        <ChevronDown aria-hidden strokeWidth={1.5} className={cn("size-4 text-muted-foreground transition-transform duration-200 motion-reduce:transition-none", open && "rotate-180")} />
      </button>
      <div id={id} hidden={!open} className="border-t border-border px-4 py-2">
        {items.length === 0 ? (
          <p className="py-2 text-sm text-muted-foreground">Everything needed is filled in.</p>
        ) : (
          <ul className="divide-y divide-border/0">
            {required.map((i) => (
              <Item key={i.code} item={i} />
            ))}
            {warnings.map((i) => (
              <Item key={i.code} item={i} warning />
            ))}
          </ul>
        )}
        <p className="pb-1 text-xs text-muted-foreground">Publishing comes in a later step. For now products stay drafts.</p>
      </div>
    </div>
  );
}
