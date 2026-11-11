import { cn } from "@/lib/utils";

type PanelProps = {
  title: string;
  description?: string;
  action?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
};

/** A titled, bordered area of a page. Never nest one inside another. */
export function Panel({ title, description, action, children, className }: PanelProps) {
  return (
    <section className={cn("flex min-w-0 flex-col border border-border bg-background", className)}>
      <header className="flex items-start justify-between gap-4 border-b border-border px-4 py-3 sm:px-5">
        <div className="min-w-0">
          <h2 className="text-sm font-medium text-foreground">{title}</h2>
          {description ? <p className="mt-0.5 text-xs text-muted-foreground">{description}</p> : null}
        </div>
        {action ? <div className="shrink-0">{action}</div> : null}
      </header>
      <div className="flex-1 p-4 sm:p-5">{children}</div>
    </section>
  );
}
