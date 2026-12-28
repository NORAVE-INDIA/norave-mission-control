"use client";

import { CircleCheck, Hourglass, LifeBuoy, Mail, MessageCircleQuestion, MessageCircleReply, PackageSearch, PackageX, Ruler, Undo2, type LucideIcon } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { Button } from "@/components/ui/button";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { MarkAllSeen, NewsElsewhere, RowDot } from "@/features/news/components/news-bits";
import { Pagination } from "@/components/shared/pagination";
import { PillGroup } from "@/components/shared/pill-group";
import { StateMark } from "@/components/shared/state-mark";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { TestMark } from "@/features/orders/components/order-parts";
import { formatDateIst } from "@/lib/format";

import { useTicketCounts, useTickets } from "../api/hooks";
import { TOPIC_WORDS, type TicketRow, ticketStateText } from "../api/schemas";
import { ClockMark } from "./clock-mark";
import { TicketSheet } from "./ticket-sheet";

const STATES = ["open", "closed", ""] as const;

/** The address part of one page of Complaints. */
export function complaintsQuery(state: string, page: number, size: number): string {
  const q = new URLSearchParams({ page: String(page), size: String(size) });
  if (state === "open" || state === "closed") q.set("state", state);
  return q.toString();
}

function NumberCell({ ticket: t }: { ticket: TicketRow }) {
  return (
    <span className="flex items-center gap-2">
      <span className="font-medium text-foreground tabular-nums">{t.number}</span>
      {t.is_test ? <TestMark /> : null}
      <RowDot tab="/complaints" row={t.id} />
    </span>
  );
}

/** How a ticket stands as a mark (E10b): waiting for us needs a look, answered waits on the shopper, closed is done. */
function StateCell({ ticket: t }: { ticket: TicketRow }) {
  const closed = t.state === "closed";
  const icon = closed ? CircleCheck : t.waiting ? Hourglass : MessageCircleReply;
  return (
    <StateMark icon={icon} tone={closed ? "good" : t.waiting ? "look" : "wait"}>
      {ticketStateText(t)}
    </StateMark>
  );
}

const TOPIC_ICON: Record<string, LucideIcon> = { not_arrived: PackageSearch, damaged: PackageX, size: Ruler, cancel_change: Undo2, other: MessageCircleQuestion, question: Mail };

/** Where a question came from, in the place an order number would stand. */
const NO_ORDER = "Contact page";

/** What happened, with its icon so the kind of trouble is seen before it is read (E10b). */
function TopicCell({ topic }: { topic: string }) {
  const Icon = TOPIC_ICON[topic] ?? MessageCircleQuestion;
  return (
    <span className="inline-flex items-center gap-2 text-sm">
      <Icon aria-hidden className="size-4 shrink-0 text-muted-foreground" strokeWidth={1.5} />
      {TOPIC_WORDS[topic] ?? topic}
    </span>
  );
}

/**
 * Complaints (S10a1-3): every Help with this order ticket, the open ones oldest first so the month's clock is in
 * view, with what happened, its order and whether the shopper waits for us. A ticket opens in a side panel.
 */
export function ComplaintsView() {
  const { params, page, size, go } = useListParams();
  // Open is the page's own view; All is kept in the address as "all" so a link to it stays on All.
  const raw = params.get("state");
  const state = raw === null ? "open" : raw === "all" ? "" : raw;
  const tickets = useTickets(complaintsQuery(state, page, size));
  const counts = useTicketCounts().data;
  const [clicked, setOpen] = useState<string | null>(null);
  const open = clicked ?? params.get("open");
  const options = STATES.map((s) => ({
    value: s,
    label: s === "open" ? `Open${counts ? ` ${counts.open}` : ""}` : s === "closed" ? `Closed${counts ? ` ${counts.closed}` : ""}` : "All",
  }));

  const columns = useMemo<Column<TicketRow>[]>(
    () => [
      { id: "number", header: "Ticket", cell: (t) => <NumberCell ticket={t} /> },
      { id: "topic", header: "What happened", cell: (t) => <TopicCell topic={t.topic} /> },
      { id: "order", header: "Order", cell: (t) => <span className="grid"><span className="text-sm tabular-nums">{t.order_number || NO_ORDER}</span>{t.shopper ? <span className="truncate text-xs text-muted-foreground">{t.shopper}</span> : null}</span> },
      { id: "opened", header: "Opened", cell: (t) => <span className="text-sm whitespace-nowrap">{formatDateIst(new Date(t.opened_at))}</span> },
      { id: "clock", header: "Clock", cell: (t) => <ClockMark ticket={t} /> },
      { id: "state", header: "State", cell: (t) => <StateCell ticket={t} /> },
    ],
    [],
  );
  const pastEnd = Boolean(tickets.data) && !tickets.isPlaceholderData && tickets.data?.items.length === 0 && page > 1;
  useEffect(() => {
    if (pastEnd) go({ page: "" });
  }, [pastEnd, go]);

  return (
    <>
      <PageHeader title="Complaints" action={<MarkAllSeen tab="/complaints" />} description="Help with an order and questions from the contact page. Each shopper was promised a reply within 48 hours; the law gives a month to settle it. The clock turns amber at three weeks and red at four." />
      {counts && counts.red + counts.amber > 0 ? (
        <p role="status" className="mb-4 border-l-2 border-danger pl-3 text-sm text-foreground">
          {counts.red > 0 ? `${counts.red} past four weeks. ` : ""}
          {counts.amber - counts.red > 0 ? `${counts.amber - counts.red} past three weeks.` : ""}
        </p>
      ) : null}
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <PillGroup label="Complaints by state" options={options} value={state} onChange={(v) => go({ state: v === "open" ? "" : v || "all", page: "" })} />
      </div>
      {tickets.data ? <NewsElsewhere tab="/complaints" shown={tickets.data.items.map((t) => t.id)} onOpen={setOpen} /> : null}
      {tickets.isPending || pastEnd ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={columns.length} />
        </div>
      ) : tickets.error ? (
        <div className="border border-border">
          <LoadFailed icon={LifeBuoy} title="The complaints did not load" error={tickets.error} onRetry={() => void tickets.refetch()} />
        </div>
      ) : tickets.data.items.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={LifeBuoy} title={state === "open" ? "Nothing waiting" : "No complaints here"} text={state === "open" ? "When a shopper asks for help with an order or sends a question, it appears here with its clock." : "Closed tickets stay here as the record."} action={state === "open" ? undefined : <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ state: "", page: "" })}>Show open complaints</Button>} />
        </div>
      ) : (
        <div className="border border-border">
          <EntityTable
            label="Complaints"
            columns={columns}
            rows={tickets.data.items}
            rowKey={(t) => t.id}
            onRowClick={(t) => setOpen(t.id)}
            renderCard={(t) => (
              <button type="button" onClick={() => setOpen(t.id)} className="grid w-full gap-1.5 text-left">
                <span className="flex items-center justify-between gap-2">
                  <NumberCell ticket={t} />
                  <ClockMark ticket={t} />
                </span>
                <TopicCell topic={t.topic} />
                <span className="text-xs text-muted-foreground">{[t.order_number || NO_ORDER, t.shopper, formatDateIst(new Date(t.opened_at))].filter(Boolean).join(", ")}</span>
                <StateCell ticket={t} />
              </button>
            )}
          />
          <Pagination page={page} size={size} total={tickets.data.total} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </div>
      )}
      <TicketSheet id={open} onClose={() => { setOpen(null); if (params.get("open")) go({ open: "" }); }} />
    </>
  );
}
