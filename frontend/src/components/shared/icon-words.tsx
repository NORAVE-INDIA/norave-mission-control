import type { LucideIcon } from "lucide-react";
import { createElement } from "react";

import { cn } from "@/lib/utils";

/** A small grey icon and its words, so a kind of thing reads at a glance (E10): a source, a place, a category, an account. */
export function IconWords({ icon, children, className }: { icon: LucideIcon; children: React.ReactNode; className?: string }) {
  return (
    <span className={cn("inline-flex min-w-0 items-center gap-1.5", className)}>
      {createElement(icon, { "aria-hidden": true, className: "size-4 shrink-0 text-muted-foreground", strokeWidth: 1.5 })}
      <span className="min-w-0 truncate">{children}</span>
    </span>
  );
}
