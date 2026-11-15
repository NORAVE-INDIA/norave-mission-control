"use client";

import Link from "next/link";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatClockSeconds, formatDateTime } from "@/lib/format";

import { useSession } from "@/features/auth/components/session-provider";
import { usePersonOfVisit } from "@/features/people/api/hooks";

import { useVisit } from "../api/hooks";
import type { Visit, VisitEvent } from "../api/schemas";
import { deviceLabel, lengthText, pagesText, placeText, sourceLabel } from "../lib/visits";

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <div className="grid gap-0.5">
      <dt className="tracking-label text-[0.65rem] uppercase text-muted-foreground">{label}</dt>
      <dd className="text-sm text-foreground">{value}</dd>
    </div>
  );
}

/** One visit as a vertical rail: a dot and a sentence for everything the person did, oldest first. */
export function VisitTimeline({ events }: { events: VisitEvent[] }) {
  if (events.length === 0) return <p className="text-sm text-muted-foreground">Nothing was recorded for this visit yet.</p>;
  return (
    <ol aria-label="What this visit did" className="relative ml-1.5 border-l border-border">
      {events.map((e, i) => (
        <li key={`${e.at}-${i}`} className="relative pb-5 pl-5 last:pb-0">
          <span aria-hidden className={i === events.length - 1 ? "absolute top-1.5 -left-[4.5px] size-2 rounded-full bg-foreground" : "absolute top-1.5 -left-[4.5px] size-2 rounded-full bg-muted-foreground"} />
          <p className="text-xs text-muted-foreground tabular-nums">{formatClockSeconds(new Date(e.at))}</p>
          <p className="text-sm text-foreground">{e.text}</p>
        </li>
      ))}
    </ol>
  );
}

export function VisitTimelineSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="relative ml-1.5 border-l border-border">
      {Array.from({ length: 6 }, (_, i) => (
        <div key={i} className="grid gap-1.5 pb-5 pl-5">
          <Skeleton className="h-2.5 w-16" />
          <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
        </div>
      ))}
    </div>
  );
}

function Summary({ visit }: { visit: Visit }) {
  return (
    <dl className="grid grid-cols-2 gap-x-4 gap-y-4 border-b border-border p-4 sm:p-5">
      <Fact label="Came from" value={visit.campaign ? `${sourceLabel(visit.source)}, ${visit.campaign}` : sourceLabel(visit.source)} />
      <Fact label="Place" value={placeText(visit)} />
      <Fact label="Device" value={deviceLabel(visit.device)} />
      <Fact label="Pages" value={pagesText(visit.pages)} />
      <Fact label="Time on the store" value={lengthText(visit.seconds)} />
      <Fact label="Visitor" value={visit.returning_visitor ? "Been here before" : "First time seen"} />
    </dl>
  );
}

/** A visit opened from a list: what it was, then the timeline. */
export function VisitSheet({ id, onClose, hidePersonLink = false }: { id: string | null; onClose: () => void; /** Set when the visit is opened from that person's own panel, where the link would lead nowhere. */ hidePersonLink?: boolean }) {
  const detail = useVisit(id);
  const { can } = useSession();
  // A visit that belongs to a person links to them, for people allowed to look at people.
  const person = usePersonOfVisit(id, can("people.view") && !hidePersonLink).data?.person_id ?? null;
  const visit = detail.data?.visit;
  return (
    <DetailSheet open={id !== null} onOpenChange={(o) => !o && onClose()} title={visit ? `Visit from ${sourceLabel(visit.source)}` : "Visit"} description={visit ? formatDateTime(new Date(visit.started_at)) : undefined}>
      {detail.error ? (
        <p role="alert" className="p-4 text-sm text-danger sm:p-5">{errorMessage(detail.error)}</p>
      ) : visit ? (
        <>
          <Summary visit={visit} />
          {person && !hidePersonLink ? (
            <p className="border-b border-border px-4 py-3 text-sm text-foreground sm:px-5">
              This visit belongs to a person on a list.{" "}
              <Link href={`/people?open=${encodeURIComponent(person)}`} className="underline underline-offset-4">
                See the person
              </Link>
            </p>
          ) : null}
          <div className="p-4 sm:p-5">
            <h3 className="mb-4 text-sm font-medium text-foreground">What they did</h3>
            <VisitTimeline events={detail.data?.events ?? []} />
          </div>
        </>
      ) : (
        <div className="p-4 sm:p-5">
          <VisitTimelineSkeleton />
        </div>
      )}
    </DetailSheet>
  );
}
