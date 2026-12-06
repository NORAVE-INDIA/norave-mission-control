"use client";

import { DndContext, DragOverlay, KeyboardSensor, MouseSensor, TouchSensor, closestCorners, useSensor, useSensors, type DragEndEvent, type DragStartEvent } from "@dnd-kit/core";
import { ChevronRight, Plus, SquareKanban } from "lucide-react";
import { useEffect, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { UserAvatar } from "@/components/shared/user-avatar";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { MarkAllSeen } from "@/features/news/components/news-bits";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type Card, LANES, LANE_WORDS, type Lane, useBoard, useMoveCard, useRemoveCard } from "../api/board";
import { ANYONE, type BoardFilters, type GroupBy, type SortKey, filterCards, lanesOf, personOptions } from "../lib/board-filters";
import { CardFace } from "./board-card";
import { BoardColumn } from "./board-column";
import { BoardToolbar } from "./board-toolbar";
import { CardForm } from "./card-form";

const SORTS: SortKey[] = ["due", "newest", "alpha"];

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

type Columns = {
  cards: Card[];
  row: string;
  litId: string | null;
  sort: SortKey;
  now: number;
  onMove: (card: Card, lane: Lane) => void;
  onEdit: (card: Card) => void;
  onRemove: (card: Card) => void;
};

/** The three columns, for the whole board or one person's row. */
function ColumnStrip({ cards, row, litId, sort, now, onMove, onEdit, onRemove }: Columns) {
  const lanes = lanesOf(cards, sort, now);
  return (
    <div className="grid gap-4 md:grid-cols-3">
      {LANES.map((l) => (
        <BoardColumn
          key={`${row}:${l}`}
          zone={`${row}:${l}`}
          lane={l}
          cards={lanes[l].cards}
          older={lanes[l].older}
          litId={litId}
          onMove={onMove}
          onEdit={onEdit}
          onRemove={onRemove}
        />
      ))}
    </div>
  );
}

/** A person's row header, after Velocity's swimlane header: open or fold the row. */
function RowHeader({ name, count, open, onToggle }: { name: string; count: number; open: boolean; onToggle: () => void }) {
  return (
    <button type="button" onClick={onToggle} aria-expanded={open} className="flex min-h-11 w-full items-center gap-3 border-b border-border py-2 text-left">
      <ChevronRight aria-hidden className={cn("size-4 shrink-0 transition-transform duration-150", open && "rotate-90")} strokeWidth={1.5} />
      <UserAvatar name={name} src={null} className="size-6 text-[0.6rem]" />
      <span className="text-sm text-foreground">{name}</span>
      <span className="text-xs text-muted-foreground tabular-nums">{count}</span>
    </button>
  );
}

function filtersOf(params: URLSearchParams): BoardFilters {
  const sort = params.get("sort");
  return {
    q: params.get("q") ?? "",
    forId: params.get("for") ?? "",
    sort: SORTS.some((s) => s === sort) ? (sort as SortKey) : "due",
    group: params.get("rows") === "person" ? "person" : "none",
  };
}

/**
 * The team board (Phase 12e), after Velocity's board: who is doing what, in To do, Doing and Done. Everyone reads it;
 * everyone but viewers adds cards and moves their own; owners and admins move any. Cards drag between columns with a
 * mouse, a long press or the keyboard, and every card's menu moves it too. The toolbar's choices live in the address.
 */
export function BoardView() {
  const board = useBoard();
  const move = useMoveCard();
  const remove = useRemoveCard();
  const { params, go } = useListParams();
  const filters = filtersOf(params);
  const litId = params.get("card");
  const [editing, setEditing] = useState<{ card: Card | null; lane: Lane } | null>(null);
  const [removing, setRemoving] = useState<Card | null>(null);
  const [dragging, setDragging] = useState<Card | null>(null);
  const [folded, setFolded] = useState<Set<string>>(new Set());
  const [notice, say] = useTransientMessage(6000);
  const [now] = useState(() => Date.now());
  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 8 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 250, tolerance: 5 } }),
    useSensor(KeyboardSensor),
  );

  const data = board.data;
  useEffect(() => {
    if (litId && data) document.getElementById(`card-${litId}`)?.scrollIntoView({ block: "center", behavior: "smooth" });
  }, [litId, data]);

  // Always from the board as it is now, so a retry after someone else's change goes at the new version.
  const latest = (id: string) => data?.cards.find((c) => c.id === id);
  const onMove = (card: Card, lane: Lane) => {
    const now = latest(card.id) ?? card;
    // One move at a time: a second tap while the first saves would go at the old version.
    if (move.isPending || now.lane === lane) return;
    move.mutate({ id: now.id, version: now.version, lane }, { onSuccess: () => say(`Moved to ${LANE_WORDS[lane]}.`), onError: (e) => say(errorMessage(e)) });
  };
  const onDragStart = (e: DragStartEvent) => setDragging(latest(String(e.active.id)) ?? null);
  const onDragEnd = (e: DragEndEvent) => {
    setDragging(null);
    const lane = e.over?.data.current?.lane as Lane | undefined;
    const card = latest(String(e.active.id));
    if (lane && card?.can_change) onMove(card, lane);
  };

  const shownCards = data ? filterCards(data.cards, filters) : [];
  const people = data ? personOptions(data.cards) : [];
  const rows = data && filters.group === "person" ? personOptions(shownCards) : [];
  const onChange = (next: Partial<BoardFilters>) =>
    go({
      ...(next.q !== undefined ? { q: next.q } : {}),
      ...(next.forId !== undefined ? { for: next.forId } : {}),
      ...(next.sort !== undefined ? { sort: next.sort === "due" ? "" : next.sort } : {}),
      ...(next.group !== undefined ? { rows: (next.group as GroupBy) === "person" ? "person" : "" } : {}),
    });
  const handlers = {
    litId,
    sort: filters.sort,
    now,
    onMove,
    onEdit: (card: Card) => setEditing({ card: latest(card.id) ?? card, lane: card.lane }),
    onRemove: setRemoving,
  };

  return (
    <>
      <PageHeader
        title="Board"
        description={data && !data.can_add ? "Who is doing what." : "Who is doing what. A card moves from To do to Doing to Done; drag it, or use its menu."}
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
      ) : data && data.cards.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={SquareKanban} title="Nothing on the board yet" text={data.can_add ? "Add the first card with Add a card." : "Cards appear here once the team adds them."} />
        </div>
      ) : data ? (
        <>
          <BoardToolbar
            filters={filters}
            people={people}
            me={data.me}
            total={data.cards.length}
            shown={shownCards.length}
            onChange={onChange}
            onClear={() => go({ q: "", for: "" })}
          />
          {data.can_add ? <p className="mb-3 text-xs text-muted-foreground">You move the cards you made or that are for you; owners and admins move any.</p> : null}
          <DndContext sensors={sensors} collisionDetection={closestCorners} onDragStart={onDragStart} onDragEnd={onDragEnd} onDragCancel={() => setDragging(null)}>
            <div className={cn(move.isPending && "opacity-80")}>
              {shownCards.length === 0 ? (
                <p className="border border-border p-6 text-center text-sm text-muted-foreground">No card matches. Try other words, or everyone.</p>
              ) : filters.group === "none" ? (
                <ColumnStrip cards={shownCards} row="all" {...handlers} />
              ) : (
                <div className="grid gap-6">
                  {rows.map((r) => {
                    const open = !folded.has(r.id);
                    return (
                      <section key={r.id} aria-label={`${r.id === ANYONE ? "For anyone" : r.name}, ${r.count} ${r.count === 1 ? "card" : "cards"}`} className="grid gap-3">
                        <RowHeader
                          name={r.id === ANYONE ? "For anyone" : r.name}
                          count={r.count}
                          open={open}
                          onToggle={() =>
                            setFolded((f) => {
                              const next = new Set(f);
                              if (next.has(r.id)) next.delete(r.id);
                              else next.add(r.id);
                              return next;
                            })
                          }
                        />
                        {open ? <ColumnStrip cards={shownCards.filter((c) => (c.for_id || ANYONE) === r.id)} row={r.id} {...handlers} /> : null}
                      </section>
                    );
                  })}
                </div>
              )}
            </div>
            <DragOverlay dropAnimation={null}>{dragging ? <CardFace card={dragging} lifted /> : null}</DragOverlay>
          </DndContext>
        </>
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
        onConfirm={() => {
          const card = removing && (latest(removing.id) ?? removing);
          if (card) remove.mutate({ id: card.id, version: card.version }, { onSuccess: () => setRemoving(null) });
        }}
      />
    </>
  );
}
