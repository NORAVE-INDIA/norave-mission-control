"use client";

import { useDraggable } from "@dnd-kit/core";
import { ArrowRightLeft, CalendarDays, ExternalLink, MoreHorizontal, Pencil, Trash2 } from "lucide-react";
import Link from "next/link";
import { memo } from "react";

import { dayLabel } from "@/components/shared/date-field";
import { UserAvatar } from "@/components/shared/user-avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { NewsPart, RowDot } from "@/features/news/components/news-bits";
import { cn } from "@/lib/utils";

import { type Card, LANES, LANE_WORDS, type Lane } from "../api/board";

/** A control inside a draggable card keeps its own presses and keys, so using it never starts a drag. */
function Own({ children }: { children: React.ReactNode }) {
  const stop = (e: React.SyntheticEvent) => e.stopPropagation();
  return (
    <span className="contents" onPointerDown={stop} onKeyDown={stop}>
      {children}
    </span>
  );
}

/** What a card shows, also used for the card lifted under the pointer while it is dragged. */
export function CardFace({ card, menu, lifted = false }: { card: Card; menu?: React.ReactNode; lifted?: boolean }) {
  return (
    <div className={cn("grid gap-2 border border-border bg-background p-3", lifted && "rotate-2 shadow-lg")}>
      <div className="flex min-h-6 items-center justify-between gap-2">
        {card.due_on ? (
          <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground tabular-nums">
            <CalendarDays aria-hidden className="size-3.5" strokeWidth={1.5} />
            {dayLabel(card.due_on)}
            {card.late ? <Badge variant="destructive">Late</Badge> : null}
          </span>
        ) : (
          <span className="text-xs text-muted-foreground">No due day</span>
        )}
        {menu ? <Own>{menu}</Own> : null}
      </div>
      <p className="inline-flex min-w-0 items-start gap-2 text-sm text-foreground">
        <span className="break-words">{card.title}</span>
        <RowDot tab="/board" row={card.id} />
      </p>
      {card.note ? <p className="line-clamp-3 text-xs whitespace-pre-line text-muted-foreground">{card.note}</p> : null}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="inline-flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
          <UserAvatar name={card.for_name || "Anyone"} src={null} className="size-6 text-[0.6rem]" />
          <span className="truncate">{card.for_name ? `For ${card.for_name}` : "For anyone"}</span>
        </span>
        {card.link ? (
          <Own>
          <Link href={card.link} className="inline-flex min-h-11 items-center gap-1 text-xs text-foreground underline underline-offset-4 md:min-h-0">
            <ExternalLink aria-hidden className="size-3" strokeWidth={1.5} />
            Open the page
          </Link>
          </Own>
        ) : null}
      </div>
    </div>
  );
}

type Props = {
  card: Card;
  /** The droppable this card sits in, so a drag knows where it started. */
  zone: string;
  lit: boolean;
  onMove: (card: Card, lane: Lane) => void;
  onEdit: (card: Card) => void;
  onRemove: (card: Card) => void;
};

/**
 * One card. People who may change it drag it to another column (a mouse after a small move, a finger after a long
 * press, or the keyboard), and its menu moves, changes or removes it everywhere.
 */
export const BoardCard = memo(function BoardCard({ card, zone, lit, onMove, onEdit, onRemove }: Props) {
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({ id: card.id, data: { zone }, disabled: !card.can_change });
  const menu = card.can_change ? (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label={`Move or change: ${card.title}`} className="-my-2 -mr-2 size-11 shrink-0 md:size-8" />}>
        <MoreHorizontal aria-hidden strokeWidth={1.5} />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-52">
        {LANES.filter((l) => l !== card.lane).map((l) => (
          <DropdownMenuItem key={l} className="min-h-11 px-2 md:min-h-9" onClick={() => onMove(card, l)}>
            <ArrowRightLeft aria-hidden strokeWidth={1.5} />
            Move to {LANE_WORDS[l]}
          </DropdownMenuItem>
        ))}
        <DropdownMenuSeparator />
        <DropdownMenuItem className="min-h-11 px-2 md:min-h-9" onClick={() => onEdit(card)}>
          <Pencil aria-hidden strokeWidth={1.5} />
          Change
        </DropdownMenuItem>
        <DropdownMenuItem variant="destructive" className="min-h-11 px-2 md:min-h-9" onClick={() => onRemove(card)}>
          <Trash2 aria-hidden strokeWidth={1.5} />
          Remove
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  ) : null;
  return (
    <NewsPart row={card.id} part="" dot={false}>
      <article
        ref={setNodeRef}
        id={`card-${card.id}`}
        aria-label={card.title}
        {...attributes}
        {...listeners}
        // The drag handle is the card; its own controls (menu, link) keep their keys and clicks.
        role="article"
        aria-roledescription={card.can_change ? "card you can drag" : undefined}
        className={cn(
          "outline-none focus-visible:ring-2 focus-visible:ring-foreground",
          card.can_change && "cursor-grab touch-manipulation active:cursor-grabbing",
          isDragging && "opacity-40",
          lit && "ring-2 ring-foreground",
        )}
      >
        <CardFace card={card} menu={menu} />
      </article>
    </NewsPart>
  );
});
