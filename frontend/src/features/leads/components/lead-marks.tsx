import { CalendarCheck, CircleDot, CircleOff, Factory, Handshake, MessageSquareReply, Send, Shapes, Store, type LucideIcon } from "lucide-react";
import { memo } from "react";

import { StateMark, type Tone } from "@/components/shared/state-mark";

import type { LeadKind, LeadStatus } from "../api/schemas";
import { statusLabel } from "../lib/contact";

/** One icon per place a lead stands and per kind, shared by the list and the lead's own cards (E10c). */
export const STATUS_ICONS: Record<LeadStatus, LucideIcon> = { new: CircleDot, contacted: Send, replied: MessageSquareReply, visiting: CalendarCheck, partner: Handshake, not_interested: CircleOff };
export const KIND_ICONS: Record<LeadKind, LucideIcon> = { supplier: Factory, shop: Store, other: Shapes };

// They replied, so it is our turn; a partner is the good end; not interested is closed.
const TONES: Record<LeadStatus, Tone> = { new: "wait", contacted: "wait", replied: "look", visiting: "wait", partner: "good", not_interested: "off" };

/** Where a lead stands, as a mark. */
export const LeadStatusMark = memo(function LeadStatusMark({ status }: { status: string }) {
  const known = status in TONES ? (status as LeadStatus) : "new";
  return (
    <StateMark icon={STATUS_ICONS[known]} tone={TONES[known]}>
      {statusLabel(status)}
    </StateMark>
  );
});

/** The kind of lead as a small framed icon beside its name, so makers and shops are told apart at a glance. */
export function KindIcon({ kind }: { kind: string }) {
  const Icon = KIND_ICONS[kind as LeadKind] ?? Shapes;
  return (
    <span aria-hidden className="grid size-9 shrink-0 place-items-center border border-border text-muted-foreground">
      <Icon className="size-4" strokeWidth={1.5} />
    </span>
  );
}
