import type { LucideIcon } from "lucide-react";

/** For "nothing here yet", "nothing matches" and "could not load", with a way forward in `action`. */
export function EmptyState({ icon: Icon, title, text, action }: { icon: LucideIcon; title: string; text?: string; action?: React.ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 px-6 py-14 text-center">
      <Icon aria-hidden className="size-6 text-muted-foreground" strokeWidth={1.25} />
      <h2 className="font-display text-lg text-foreground">{title}</h2>
      {text ? <p className="max-w-sm text-sm text-muted-foreground">{text}</p> : null}
      {action ? <div className="mt-1">{action}</div> : null}
    </div>
  );
}
