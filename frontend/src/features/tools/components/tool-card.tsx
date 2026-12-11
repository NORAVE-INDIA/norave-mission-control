import { ArrowRight, ArrowUpRight, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { memo } from "react";

import { cn } from "@/lib/utils";

type ToolCardProps = {
  id: string;
  title: string;
  description: string;
  icon: LucideIcon;
  compact?: boolean;
  disabled?: boolean;
  actionLabel?: string;
} & ({ href: string; external?: boolean; onClick?: never } | { href?: never; external?: never; onClick: () => void });

/** One whole card is one target: a link to a maker, or a button for the shared scanner. */
export const ToolCard = memo(function ToolCard({ id, title, description, icon: Icon, compact, href, external, onClick, disabled, actionLabel = "Open tool" }: ToolCardProps) {
  const labelId = `${id}-title`;
  const descriptionId = `${id}-description`;
  const className = cn(
    "group flex h-full min-w-0 scroll-mt-20 flex-col border border-border bg-background text-left text-foreground transition-colors enabled:hover:border-foreground/40 enabled:hover:bg-muted/30 enabled:active:bg-muted disabled:cursor-not-allowed focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring",
    href && "hover:border-foreground/40 hover:bg-muted/30 active:bg-muted",
    compact ? "gap-4 p-5" : "gap-6 p-5 sm:p-6",
  );
  const content = (
    <>
      <span className="flex items-start justify-between gap-4" aria-hidden>
        <span className={cn("grid place-items-center bg-muted text-foreground", compact ? "size-10" : "size-16")}>
          <Icon strokeWidth={1.25} className={compact ? "size-5" : "size-8"} />
        </span>
        {external ? <ArrowUpRight className="size-4 text-muted-foreground" strokeWidth={1.5} /> : null}
      </span>
      <span className="grid gap-2">
        <span id={labelId} className={cn("font-medium", compact ? "text-sm" : "text-base")}>{title}</span>
        <span id={descriptionId} className="text-sm leading-relaxed text-muted-foreground">
          {description}
          {external ? <span className="sr-only"> Opens in a new tab.</span> : null}
        </span>
      </span>
      {!compact ? (
        <span aria-hidden className="mt-auto flex items-center justify-between gap-3 border-t border-border pt-4 text-xs font-medium">
          <span>{actionLabel}</span>
          <ArrowRight strokeWidth={1.5} className="size-4 text-muted-foreground group-hover:text-foreground" />
        </span>
      ) : null}
    </>
  );
  const props = { id, className, "aria-labelledby": labelId, "aria-describedby": descriptionId };
  if (href) {
    return external ? (
      <a {...props} href={href} target="_blank" rel="noopener noreferrer">{content}</a>
    ) : (
      <Link {...props} href={href}>{content}</Link>
    );
  }
  return <button {...props} type="button" disabled={disabled} onClick={onClick} aria-haspopup="dialog">{content}</button>;
});
