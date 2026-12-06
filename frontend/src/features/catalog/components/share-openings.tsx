"use client";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { NewsPart } from "@/features/news/components/news-bits";
import { errorMessage } from "@/lib/api/client";
import { formatStamp, formatUptime } from "@/lib/format";

import { type ShareOpening, useShareOpenings } from "../api/share-links";

/** Time on the page in plain words. */
export function timeOnPage(seconds: number): string {
  return seconds < 60 ? "Under a minute" : formatUptime(seconds);
}

function OpeningsSkeleton() {
  return (
    <ul aria-busy aria-label="Loading" className="grid gap-3">
      {Array.from({ length: 4 }, (_, i) => (
        <li key={i} className="grid gap-1.5">
          <Skeleton className={`h-3.5 ${skeletonWidth(i)}`} />
          <Skeleton className={`h-3 ${skeletonWidth(i + 3)}`} />
        </li>
      ))}
    </ul>
  );
}

function Row({ o }: { o: ShareOpening }) {
  return (
    <li className="grid gap-0.5 border-b border-border py-2.5 last:border-b-0">
      <span className="truncate text-sm text-foreground">{o.email || "Without an email"}</span>
      <span className="text-xs text-muted-foreground tabular-nums">
        {formatStamp(o.opened_at)}, {timeOnPage(o.seconds).toLowerCase()} on the page
      </span>
    </li>
  );
}

/**
 * Who opened a share link (Phase 17c), newest first: the checked email (or none, for a link without a gate), when, and
 * how long they stayed. The emails are people's, so only those who make links see them. Its Blinking Dot lands here.
 */
export function ShareOpenings({ linkId, allowed }: { linkId: string; allowed: boolean }) {
  const openings = useShareOpenings(linkId, allowed);
  const items = openings.data?.items ?? [];
  return (
    <NewsPart row={linkId} part="openings" className="grid gap-2">
      <h3 className="text-xs tracking-label text-muted-foreground uppercase">
        {!allowed || openings.isPending || openings.error ? "Opened" : items.length === 0 ? "Not opened yet" : `Opened ${items.length === 1 ? "once" : `${items.length} times`}${items.length >= 200 ? " or more" : ""}`}
      </h3>
      {!allowed ? (
        <p className="text-sm text-muted-foreground">Only owners, admins and editors see who opened a link.</p>
      ) : openings.isPending ? (
        <OpeningsSkeleton />
      ) : openings.error ? (
        <p role="alert" className="text-sm text-danger">{errorMessage(openings.error)}</p>
      ) : items.length === 0 ? (
        <p className="text-sm text-muted-foreground">Each visit shows here, newest first.</p>
      ) : (
        <ul>
          {items.map((o) => (
            <Row key={o.id} o={o} />
          ))}
        </ul>
      )}
    </NewsPart>
  );
}
