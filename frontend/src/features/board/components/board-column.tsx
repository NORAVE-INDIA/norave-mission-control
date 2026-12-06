"use client";

import { useDroppable } from "@dnd-kit/core";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import { type Card, LANE_WORDS, type Lane } from "../api/board";
import { BoardCard } from "./board-card";

type Props = {
  /** Unique per row when the board is in rows per person ("row:lane"), else the lane. */
  zone: string;
  lane: Lane;
  cards: Card[];
  older: Card[];
  litId: string | null;
  onMove: (card: Card, lane: Lane) => void;
  onEdit: (card: Card) => void;
  onRemove: (card: Card) => void;
};

/** One column of the board: a place to drop a card, its cards, and Done before folded away. */
export function BoardColumn({ zone, lane, cards, older, litId, onMove, onEdit, onRemove }: Props) {
  const { isOver, setNodeRef } = useDroppable({ id: zone, data: { lane } });
  // A card opened from search that sits among the folded ones opens them.
  const [showOlder, setShowOlder] = useState(() => older.some((c) => c.id === litId));
  const shown = showOlder ? [...cards, ...older] : cards;
  const count = cards.length + older.length;
  return (
    <section
      ref={setNodeRef}
      aria-label={`${LANE_WORDS[lane]}, ${count === 1 ? "1 card" : `${count} cards`}`}
      className={cn("grid min-w-0 content-start gap-2 border border-border bg-surface p-3 transition-colors duration-150", isOver && "border-foreground bg-muted")}
    >
      <h2 aria-hidden className="flex items-baseline justify-between text-xs tracking-[0.2em] text-muted-foreground uppercase">
        {LANE_WORDS[lane]}
        <span className="tabular-nums">{count}</span>
      </h2>
      {shown.length === 0 ? <p className="py-4 text-center text-xs text-muted-foreground">Nothing here.</p> : null}
      {shown.map((c) => (
        <BoardCard key={c.id} card={c} zone={zone} lit={c.id === litId} onMove={onMove} onEdit={onEdit} onRemove={onRemove} />
      ))}
      {older.length > 0 ? (
        <Button type="button" variant="ghost" className="h-11 w-fit text-xs sm:h-9" onClick={() => setShowOlder((s) => !s)}>
          {showOlder ? "Fold the older ones" : `Done before, ${older.length} more`}
        </Button>
      ) : null}
    </section>
  );
}
