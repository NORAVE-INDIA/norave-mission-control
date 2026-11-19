import { cn } from "@/lib/utils";

import { sectionAnchor, type SectionId } from "../lib/readiness";
import { SECTION_ICONS } from "./section-nav";

type Props = {
  id: SectionId;
  title: string;
  description?: string;
  action?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
};

/** One section of the product editor. The id is what the section list and the readiness links scroll to. */
export function EditorSection({ id, title, description, action, children, className }: Props) {
  const headingId = `${sectionAnchor(id)}-title`;
  const Icon = SECTION_ICONS[id];
  return (
    <section id={sectionAnchor(id)} aria-labelledby={headingId} className={cn("scroll-mt-44 border border-border bg-background", className)}>
      <header className="flex flex-wrap items-start justify-between gap-3 border-b border-border px-4 py-3 sm:px-5">
        <div className="min-w-0">
          <h2 id={headingId} data-section-heading tabIndex={-1} className="flex items-center gap-2 font-display text-lg leading-snug text-foreground outline-none">
            <Icon aria-hidden className="size-4 shrink-0 text-muted-foreground" strokeWidth={1.5} />
            {title}
          </h2>
          {description ? <p className="mt-0.5 text-sm text-muted-foreground">{description}</p> : null}
        </div>
        {action ? <div className="shrink-0">{action}</div> : null}
      </header>
      <div className="p-4 sm:p-5">{children}</div>
    </section>
  );
}
