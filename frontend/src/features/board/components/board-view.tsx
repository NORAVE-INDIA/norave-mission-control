"use client";

import { ArrowRightLeft, ExternalLink, MoreHorizontal, Pencil, Plus, SquareKanban, Trash2 } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { memo, useEffect, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { dayLabel } from "@/components/shared/date-field";
import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { MarkAllSeen, NewsPart, RowDot } from "@/features/news/components/news-bits";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type Board, type Card, LANES, LANE_WORDS, type Lane, useBoard, useMoveCard, useRemoveCard } from "../api/board";
import { CardForm } from "./card-form";

/** Done cards older than this fold under "Done before". */
const FOLD_DAYS = 30;

type CardProps = {
  card: Card;
  lit: boolean;
  onMove: (card: Card, lane: Lane) => void;
  onEdit: (card: Card) => void;
  onRemove: (card: Card) => void;
};

/**
 * One card. People who may change it drag it to another column on a computer (the browser's own drag, no motion per
 * card) or use its menu anywhere, which is also how a phone, a keyboard and a screen reader move it.
 */
const BoardCard = memo(function BoardCard({ card, lit, onMove, onEdit, onRemove }: CardProps) {
  return (
    <NewsPart row={card.id} part="" dot={false}>
      <article
        id={`card-${card.id}`}
        aria-label={card.title}
        draggable={card.can_change}
        onDragStart={(e) => {
          e.dataTransfer.setData("text/x-board-card", card.id);
          e.dataTransfer.effectAllowed = "move";
        }}
        className={cn(
          "grid gap-2 border border-border bg-background p-3 transition-shadow duration-150",
          card.can_change && "cursor-grab active:cursor-grabbing",
          lit && "ring-2 ring-foreground",
        )}
      >
        <div className="flex items-start justify-between gap-2">
          <p className="inline-flex min-w-0 items-center gap-2 text-sm text-foreground">
            <span className="break-words">{card.title}</span>
            <RowDot tab="/board" row={card.id} />
          </p>
          {card.can_change ? (
            <DropdownMenu>
              <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label={`Move or change: ${card.title}`} className="-mt-1 -mr-1 size-11 shrink-0 md:size-8" />}>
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
          ) : null}
        </div>
        {card.note ? <p className="line-clamp-3 text-xs whitespace-pre-line text-muted-foreground">{card.note}</p> : null}
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <span>{card.for_name ? `For ${card.for_name}` : "For anyone"}</span>
          {card.due_on ? (
            <span className="inline-flex items-center gap-1.5 tabular-nums">
              Due {dayLabel(card.due_on)}
              {card.late ? <Badge variant="destructive">Late</Badge> : null}
            </span>
          ) : null}
          {card.link ? (
            <Link href={card.link} className="inline-flex min-h-11 items-center gap-1 text-foreground underline underline-offset-4 md:min-h-0">
              <ExternalLink aria-hidden className="size-3" strokeWidth={1.5} />
              Open the page
            </Link>
          ) : null}
        </div>
      </article>
    </NewsPart>
  );
});

type LaneProps = {
  lane: Lane;
  cards: Card[];
  older: Card[];
  litId: string | null;
  onMove: (card: Card, lane: Lane) => void;
  onEdit: (card: Card) => void;
  onRemove: (card: Card) => void;
  onDropCard: (id: string, lane: Lane) => void;
};

function LaneColumn({ lane, cards, older, litId, onMove, onEdit, onRemove, onDropCard }: LaneProps) {
  const [over, setOver] = useState(false);
  const [showOlder, setShowOlder] = useState(false);
  const shown = showOlder ? [...cards, ...older] : cards;
  const count = cards.length + older.length;
  return (
    <section
      aria-label={`${LANE_WORDS[lane]}, ${count === 1 ? "1 card" : `${count} cards`}`}
      onDragOver={(e) => {
        if (!e.dataTransfer.types.includes("text/x-board-card")) return;
        e.preventDefault();
        setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => {
        setOver(false);
        const id = e.dataTransfer.getData("text/x-board-card");
        if (id) onDropCard(id, lane);
      }}
      className={cn("grid content-start gap-2 border border-border bg-surface p-3 transition-colors duration-150", over && "border-foreground")}
    >
      <h2 aria-hidden className="flex items-baseline justify-between text-xs tracking-[0.2em] text-muted-foreground uppercase">
        {LANE_WORDS[lane]}
        <span className="tabular-nums">{count}</span>
      </h2>
      {shown.length === 0 ? <p className="py-4 text-center text-xs text-muted-foreground">Nothing here.</p> : null}
      {shown.map((c) => (
        <BoardCard key={c.id} card={c} lit={c.id === litId} onMove={onMove} onEdit={onEdit} onRemove={onRemove} />
      ))}
      {older.length > 0 ? (
        <Button type="button" variant="ghost" className="h-11 w-fit text-xs sm:h-9" onClick={() => setShowOlder((s) => !s)}>
          {showOlder ? "Fold the older ones" : `Done before, ${older.length} more`}
        </Button>
      ) : null}
    </section>
  );
}

/** The board while it loads, in its shape: three columns of cards. */
export function BoardSkeleton() {
  return (
    <div aria-busy aria-label="Loading the board" className="grid gap-4 md:grid-cols-3">
      {LANES.map((l, i) => (
        <div key={l} className="grid content-start gap-2 border border-border p-3">
          <Skeleton className="h-3 w-16" />
          {[0, 1, 2].slice(0, 3 - i).map((j) => (
            <div key={j} className="grid gap-2 border border-border p-3">
              <Skeleton className={cn("h-4", skeletonWidth(i + j))} />
              <Skeleton className={cn("h-3", skeletonWidth(i + j + 2))} />
            </div>
          ))}
        </div>
      ))}
    </div>
  );
}

function lanesOf(board: Board, now: number) {
  const cut = now - FOLD_DAYS * 86_400_000;
  const by: Record<Lane, { cards: Card[]; older: Card[] }> = { todo: { cards: [], older: [] }, doing: { cards: [], older: [] }, done: { cards: [], older: [] } };
  const order = (a: Card, b: Card) => (a.due_on || "9999").localeCompare(b.due_on || "9999") || b.moved_at.localeCompare(a.moved_at);
  for (const c of board.cards) {
    if (c.lane === "done" && Date.parse(c.moved_at) < cut) by.done.older.push(c);
    else by[c.lane].cards.push(c);
  }
  by.todo.cards.sort(order);
  by.doing.cards.sort(order);
  return by;
}

/**
 * The team board (Phase 12e): who is doing what, in To do, Doing and Done. Everyone reads it; everyone but viewers adds
 * cards and moves their own; owners and admins move any. A card opened from search (?card=) is shown lit.
 */
export function BoardView() {
  const board = useBoard();
  const move = useMoveCard();
  const remove = useRemoveCard();
  const params = useSearchParams();
  const litId = params.get("card");
  const [editing, setEditing] = useState<{ card: Card | null; lane: Lane } | null>(null);
  const [removing, setRemoving] = useState<Card | null>(null);
  const [notice, say] = useTransientMessage(6000);
  const [now] = useState(() => Date.now());

  useEffect(() => {
    if (litId && board.data) document.getElementById(`card-${litId}`)?.scrollIntoView({ block: "center", behavior: "smooth" });
  }, [litId, board.data]);

  const onMove = (card: Card, lane: Lane) =>
    move.mutate({ id: card.id, version: card.version, lane }, { onSuccess: () => say(`Moved to ${LANE_WORDS[lane]}.`), onError: (e) => say(errorMessage(e)) });
  const onDropCard = (id: string, lane: Lane) => {
    const card = board.data?.cards.find((c) => c.id === id);
    if (card && card.lane !== lane && card.can_change) onMove(card, lane);
  };

  const data = board.data;
  const lanes = data ? lanesOf(data, now) : null;
  return (
    <>
      <PageHeader
        title="Board"
        description={data && !data.can_add ? "Who is doing what." : "Who is doing what. A card moves from To do to Doing to Done; drag it on a computer, or use its menu."}
        action={
          <div className="flex flex-wrap items-center gap-2">
            <MarkAllSeen tab="/board" />
            {data?.can_add ? (
              <Button type="button" className="h-11 gap-2 sm:h-9" onClick={() => setEditing({ card: null, lane: "todo" })}>
                <Plus aria-hidden strokeWidth={1.5} />
                Add a card
              </Button>
            ) : data ? (
              <p className="max-w-56 text-xs text-muted-foreground">Viewers read the board; everyone else adds and moves cards.</p>
            ) : null}
          </div>
        }
      />
      <p role="status" aria-live="polite" className={notice ? "mb-4 border border-border bg-surface px-4 py-2 text-sm" : "sr-only"}>
        {notice}
      </p>
      {board.isPending ? (
        <BoardSkeleton />
      ) : board.error && !data ? (
        <div className="grid gap-3">
          <p role="alert" className="text-sm text-danger">
            {errorMessage(board.error)}
          </p>
          <Button variant="outline" className="h-11 w-fit sm:h-9" onClick={() => void board.refetch()}>
            Try again
          </Button>
        </div>
      ) : data && lanes ? (
        data.cards.length === 0 ? (
          <div className="border border-border">
            <EmptyState icon={SquareKanban} title="Nothing on the board yet" text={data.can_add ? "Add the first card with Add a card." : "Cards appear here once the team adds them."} />
          </div>
        ) : (
          <>
            {data.can_add ? <p className="mb-3 text-xs text-muted-foreground">You move the cards you made or that are for you; owners and admins move any.</p> : null}
            <div className={cn("grid gap-4 md:grid-cols-3", move.isPending && "opacity-80")}>
              {LANES.map((l) => (
                <LaneColumn
                  key={l}
                  lane={l}
                  cards={lanes[l].cards}
                  older={lanes[l].older}
                  litId={litId}
                  onMove={onMove}
                  onEdit={(card) => setEditing({ card, lane: card.lane })}
                  onRemove={setRemoving}
                  onDropCard={onDropCard}
                />
              ))}
            </div>
          </>
        )
      ) : null}
      {editing && data ? <CardForm key={editing.card?.id ?? "new"} board={data} card={editing.card} lane={editing.lane} onClose={() => setEditing(null)} /> : null}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(o) => {
          if (!o && !remove.isPending) {
            setRemoving(null);
            remove.reset();
          }
        }}
        title="Remove this card?"
        description={removing ? `"${removing.title}" leaves the board. The audit log keeps what it was.` : ""}
        confirmLabel="Remove card"
        pendingLabel="Removing"
        destructive
        pending={remove.isPending}
        error={remove.error ? errorMessage(remove.error) : null}
        onConfirm={() => removing && remove.mutate({ id: removing.id, version: removing.version }, { onSuccess: () => setRemoving(null) })}
      />
    </>
  );
}
