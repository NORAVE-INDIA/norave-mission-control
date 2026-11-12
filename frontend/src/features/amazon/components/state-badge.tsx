import { CircleAlert, CircleCheck, CircleSlash } from "lucide-react";

import { cn } from "@/lib/utils";

import type { AmazonState } from "../api/schemas";
import { STATE_TEXT } from "../lib/text";

const ICON = { match: CircleCheck, differs: CircleAlert, not_on_amazon: CircleSlash } as const;

/** A state with an icon and a word, never colour alone. */
export function StateBadge({ state, className }: { state: AmazonState; className?: string }) {
  const Icon = ICON[state];
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 border px-2 py-0.5 text-xs whitespace-nowrap",
        state === "differs" ? "border-danger/40 text-danger" : state === "match" ? "border-success/40 text-success" : "border-border text-muted-foreground",
        className,
      )}
    >
      <Icon aria-hidden className="size-3.5" />
      {STATE_TEXT[state]}
    </span>
  );
}
