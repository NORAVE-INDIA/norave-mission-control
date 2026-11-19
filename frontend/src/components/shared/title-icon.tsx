import type { LucideIcon } from "lucide-react";

/** The small grey mark beside a heading or label, so a section is found at a glance. One look for every heading. */
export function TitleIcon({ icon: Icon }: { icon: LucideIcon }) {
  return <Icon aria-hidden className="size-4 shrink-0 text-muted-foreground" strokeWidth={1.5} />;
}
