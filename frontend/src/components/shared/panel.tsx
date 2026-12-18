import type { LucideIcon } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { cn } from "@/lib/utils";

type PanelProps = {
  /** For a link that jumps here (a tile, a search result). */
  id?: string;
  title: string;
  /** A small mark before the title, so the panel is found at a glance. */
  icon?: LucideIcon;
  description?: string;
  action?: React.ReactNode;
  /** Puts a wide action (a row of pills) under the title on phones instead of squeezing the title beside it. */
  stackAction?: boolean;
  children: React.ReactNode;
  className?: string;
};

/** A titled, bordered area of a page. Never nest one inside another. */
export function Panel({ id, title, icon: Icon, description, action, stackAction, children, className }: PanelProps) {
  return (
    <section id={id} className={cn("flex min-w-0 flex-col border border-border bg-background", className)}>
      <header className={cn("flex items-start justify-between gap-4 border-b border-border px-4 py-3 sm:px-5", stackAction && "flex-col gap-3 sm:flex-row sm:gap-4")}>
        <div className="min-w-0">
          <h2 className="flex items-center gap-2 text-sm font-medium text-foreground">
            {Icon ? <TitleIcon icon={Icon} /> : null}
            {title}
          </h2>
          {description ? <p className="mt-0.5 text-xs text-muted-foreground">{description}</p> : null}
        </div>
        {action ? <div className="shrink-0">{action}</div> : null}
      </header>
      <div className="flex-1 p-4 sm:p-5">{children}</div>
    </section>
  );
}
