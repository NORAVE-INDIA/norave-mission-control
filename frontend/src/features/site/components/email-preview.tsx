import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";

import type { EmailPreviewData } from "../lib/use-email-preview";

type Props = { title: string; data: EmailPreviewData | null; loading: boolean; note: string | null };

/**
 * The email as a customer would see it, in a sealed frame: no scripts, no way out, links do nothing here. The
 * frame is white in both themes because mail apps show the email light. It is as wide as the card and scrolls
 * inside, never sideways on the page.
 */
export function EmailPreview({ title, data, loading, note }: Props) {
  return (
    <section aria-label={`Preview of the ${title.toLowerCase()}`} aria-busy={loading} className="grid gap-2 border border-border bg-surface p-3 sm:p-4">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3">
        <p className="text-[0.6875rem] tracking-[0.18em] text-muted-foreground uppercase">As the customer sees it</p>
        <p className="text-xs text-muted-foreground">Shown with sample details</p>
      </div>
      {data ? (
        <>
          <p className="text-sm text-foreground">
            <span className="text-muted-foreground">Subject </span>
            <span data-testid="email-subject" className="break-words">{data.subject}</span>
          </p>
          <iframe title={`Preview of the ${title.toLowerCase()}`} sandbox="" referrerPolicy="no-referrer" srcDoc={data.html} className="h-[28rem] w-full border border-border bg-white" />
        </>
      ) : (
        <div data-testid="email-preview-skeleton" className="grid gap-2" aria-hidden>
          <Skeleton className="h-4 w-2/3" />
          <div className="grid gap-3 border border-border bg-white p-6 dark:bg-white/90">
            {[0, 1, 2, 3, 4].map((i) => (
              <Skeleton key={i} className={`h-3 ${skeletonWidth(i)}`} />
            ))}
          </div>
        </div>
      )}
      <p className="text-xs text-pretty text-muted-foreground">Links do not open here.</p>
      {note ? (
        <p role="status" className="text-xs text-pretty text-foreground">
          {note}
        </p>
      ) : null}
    </section>
  );
}
