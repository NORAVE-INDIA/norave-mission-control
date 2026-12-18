import type { LucideIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";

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

/** A list that did not load: what went wrong in plain words and Try again, so the page is never a dead end. */
export function LoadFailed({ icon, title, error, onRetry }: { icon: LucideIcon; title: string; error: unknown; onRetry: () => void }) {
  return (
    <div role="alert">
      <EmptyState icon={icon} title={title} text={errorMessage(error)} action={<Button variant="outline" className="h-11 px-4 sm:h-9" onClick={onRetry}>Try again</Button>} />
    </div>
  );
}
