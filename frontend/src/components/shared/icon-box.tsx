import type { LucideIcon } from "lucide-react";
import { createElement } from "react";

import { cn } from "@/lib/utils";

/** A small framed icon beside a row's name, so kinds of row are told apart at a glance (E10). Decorative: the kind is written nearby. */
export function IconBox({ icon, className }: { icon: LucideIcon; className?: string }) {
  return (
    <span aria-hidden className={cn("grid size-9 shrink-0 place-items-center border border-border text-muted-foreground", className)}>
      {createElement(icon, { className: "size-4", strokeWidth: 1.5 })}
    </span>
  );
}
