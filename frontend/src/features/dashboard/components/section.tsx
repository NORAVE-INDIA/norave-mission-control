import { cn } from "@/lib/utils";

/** One dashboard card: a small spaced label, then what it holds. An action (a switch, a link) sits beside the label. */
export function Section({ title, action, children, className }: { title: string; action?: React.ReactNode; children: React.ReactNode; className?: string }) {
  return (
    <section className={cn("grid content-start gap-3 border border-border p-4 sm:p-5", className)}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-[0.65rem] tracking-label text-muted-foreground uppercase">{title}</h3>
        {action}
      </div>
      {children}
    </section>
  );
}
