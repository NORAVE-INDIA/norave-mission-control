import { AlarmClock, Ban, CircleCheck, FilePen, PackageMinus, Send, type LucideIcon } from "lucide-react";

import { StateMark, type Tone } from "@/components/shared/state-mark";

import type { PO, PORow } from "../api/purchase-orders";

export const PO_STATE_WORDS: Record<PO["state"], string> = {
  draft: "Draft",
  ordered: "Ordered",
  received: "Received",
  closed_short: "Closed short",
  cancelled: "Cancelled",
};

// Ordered waits on the maker; received is the good end; closed short needs a look; cancelled is quiet (E10e).
const LOOK: Record<PO["state"], { icon: LucideIcon; tone: Tone }> = {
  draft: { icon: FilePen, tone: "off" },
  ordered: { icon: Send, tone: "wait" },
  received: { icon: CircleCheck, tone: "good" },
  closed_short: { icon: PackageMinus, tone: "look" },
  cancelled: { icon: Ban, tone: "off" },
};

/** Past its ready by day and not yet in. */
export function LateMark() {
  return (
    <StateMark icon={AlarmClock} tone="bad">
      Late
    </StateMark>
  );
}

/** A purchase order's state as a mark, with Late beside it when the maker is behind. */
export function POStateMarks({ r }: { r: Pick<PORow, "state" | "late"> }) {
  return (
    <span className="inline-flex flex-wrap gap-1">
      <StateMark icon={LOOK[r.state].icon} tone={LOOK[r.state].tone}>
        {PO_STATE_WORDS[r.state]}
      </StateMark>
      {r.late ? <LateMark /> : null}
    </span>
  );
}
