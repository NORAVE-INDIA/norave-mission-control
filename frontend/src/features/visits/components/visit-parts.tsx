import { Repeat2 } from "lucide-react";

import type { Visit } from "../api/schemas";
import { deviceLabel, lengthText, pagesText, placeText, sourceLabel } from "../lib/visits";

/** Where the visit came from, with the campaign under it when there is one. */
export function SourceCell({ visit }: { visit: Visit }) {
  return (
    <span className="grid min-w-0">
      <span className="font-medium text-foreground">{sourceLabel(visit.source)}</span>
      {visit.campaign ? <span className="truncate text-xs text-muted-foreground">{visit.campaign}</span> : null}
    </span>
  );
}

/** A quiet mark for someone who has been here before. */
export function ReturningMark() {
  return (
    <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
      <Repeat2 aria-hidden strokeWidth={1.5} className="size-3.5" />
      Been here before
    </span>
  );
}

/** A visit as a phone card: where from, place and device, then the page and the length. */
export function VisitCard({ visit, heading, page }: { visit: Visit; heading?: React.ReactNode; page: string }) {
  return (
    <div className="grid gap-1.5">
      {heading}
      <SourceCell visit={visit} />
      <span className="text-sm text-muted-foreground">
        {placeText(visit)}, {deviceLabel(visit.device)}
      </span>
      <span className="truncate text-sm text-foreground">{page || "/"}</span>
      <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
        <span>{pagesText(visit.pages)}</span>
        <span>{lengthText(visit.seconds)}</span>
        {visit.returning_visitor ? <ReturningMark /> : null}
      </span>
    </div>
  );
}
