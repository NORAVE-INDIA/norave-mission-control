"use client";

import { ArrowDown, ArrowUp, GripVertical } from "lucide-react";
import { AnimatePresence, motion, Reorder, useDragControls, useReducedMotion } from "motion/react";
import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/** The ids with the one at `index` moved one place up (-1) or down (1). The same list back at an edge. */
export function moveId(ids: readonly string[], index: number, by: -1 | 1): string[] {
  const to = index + by;
  const out = [...ids];
  if (to < 0 || to >= out.length) return out;
  [out[index], out[to]] = [out[to], out[index]];
  return out;
}

/** The ids with `from` taken out and put in the place of `to`. The same list back when either is missing. */
export function moveTo(ids: readonly string[], from: string, to: string): string[] {
  const a = ids.indexOf(from);
  const b = ids.indexOf(to);
  if (a < 0 || b < 0 || a === b) return [...ids];
  const out = ids.filter((id) => id !== from);
  out.splice(b, 0, from);
  return out;
}

/** The tile under a point on screen, other than the one being dragged. */
function tileUnder(x: number, y: number, self: string): string | null {
  for (const el of document.elementsFromPoint(x, y)) {
    const id = el.closest<HTMLElement>("[data-tile-id]")?.dataset.tileId;
    if (id && id !== self) return id;
  }
  return null;
}

/** Dragging is offered only while a list has fewer rows than this. Longer lists keep the buttons, as there is no room to drag across. */
export const DRAG_LIMIT = 10;

/** The order a finished drag should report: the one shown, when it differs from the saved one. */
export function orderToCommit(shown: readonly string[] | null, saved: readonly string[]): string[] | null {
  if (!shown || shown.length !== saved.length || shown.every((id, i) => id === saved[i])) return null;
  return [...shown];
}

type SortableListProps<T> = {
  items: readonly T[];
  getId: (item: T) => string;
  /** Names an item for the Move buttons and the announcements, for example the product name. */
  getLabel: (item: T) => string;
  /** The new order, as ids. The caller saves it and updates `items`. */
  onReorder: (ids: string[]) => void;
  renderItem: (item: T, index: number) => React.ReactNode;
  /** Names the list for screen readers. */
  label: string;
  /**
   * rows: content then buttons on one line. tiles: content with the buttons underneath, in a grid. stacked: for
   * rows that hold a form, the buttons sit above the content while the list is narrow (so the form gets the full
   * width) and beside it once the list itself is wide, measured on the list and not the screen.
   */
  layout?: "rows" | "tiles" | "stacked";
  disabled?: boolean;
  /** A save is running. Moves are ignored but the buttons stay enabled, so the focus is not lost. */
  pending?: boolean;
  /** Leave the Move buttons out, for a list that is shown but cannot be ordered right now. */
  readOnly?: boolean;
  /** Let a row or tile be dragged by its handle too, while the list has fewer than DRAG_LIMIT items. The buttons stay. */
  draggable?: boolean;
  /** Drag is offered below this many rows. A list with a small fixed cap (the trending rail holds 12) may raise it. */
  dragLimit?: number;
  className?: string;
};

type DragRowProps = { id: string; className: string; /** A save is running, so the handle does nothing. The row stays where it is so no open card closes. */ locked: boolean; onDragEnd: () => void; children: React.ReactNode; /** The class of the box that holds the handle and the buttons. */ boxClass: string; buttons: React.ReactNode };

/** One row of a draggable list. It follows the pointer, the others open a gap and everything springs into place. */
function DragRow({ id, className, locked, onDragEnd, children, boxClass, buttons }: DragRowProps) {
  const drag = useDragControls();
  const still = useReducedMotion() ?? false;
  const handle = (
    <div data-drag-handle aria-hidden tabIndex={-1} onPointerDown={(e) => !locked && drag.start(e)} className={cn("flex size-11 shrink-0 touch-none items-center justify-center text-muted-foreground sm:size-9", locked ? "opacity-50" : "cursor-grab active:cursor-grabbing")}>
      <GripVertical aria-hidden strokeWidth={1.5} className="size-4" />
    </div>
  );
  return (
    <Reorder.Item as="li" value={id} dragListener={false} dragControls={drag} onDragEnd={onDragEnd} whileDrag={still ? undefined : { scale: 1.01 }} transition={still ? { duration: 0 } : { type: "spring", duration: 0.3, bounce: 0.1 }} className={cn(className, "relative bg-background")}>
      {children}
      <div className={boxClass}>
        {handle}
        {buttons}
      </div>
    </Reorder.Item>
  );
}

type DragTileProps = { id: string; className: string; locked: boolean; onDragOver: (id: string, x: number, y: number) => void; onDragEnd: () => void; children: React.ReactNode; boxClass: string; buttons: React.ReactNode };

/** One tile of a draggable grid. Reorder only works along one line, so a tile follows the pointer itself, the tile under it makes room and the rest slide into place. A removed tile fades out. */
function DragTile({ id, className, locked, onDragOver, onDragEnd, children, boxClass, buttons }: DragTileProps) {
  const drag = useDragControls();
  const still = useReducedMotion() ?? false;
  const [lifted, setLifted] = useState(false);
  return (
    <motion.li
      data-tile-id={id}
      layout
      drag
      dragListener={false}
      dragControls={drag}
      dragSnapToOrigin
      onDragStart={() => setLifted(true)}
      onDrag={(_, info) => onDragOver(id, info.point.x - window.scrollX, info.point.y - window.scrollY)}
      onDragEnd={() => {
        setLifted(false);
        onDragEnd();
      }}
      initial={still ? { opacity: 0 } : { opacity: 0, scale: 0.92 }}
      animate={{ opacity: 1, scale: lifted && !still ? 1.03 : 1 }}
      exit={still ? { opacity: 0, transition: { duration: 0 } } : { opacity: 0, scale: 0.92, transition: { duration: 0.18, ease: [0.4, 0, 1, 1] } }}
      transition={still ? { duration: 0 } : { type: "spring", duration: 0.3, bounce: 0.1 }}
      className={cn(className, "bg-background", lifted ? "relative z-10 shadow-lg" : "relative")}
    >
      {children}
      <div className={boxClass}>
        <div data-drag-handle aria-hidden tabIndex={-1} onPointerDown={(e) => !locked && drag.start(e)} className={cn("flex size-11 shrink-0 touch-none items-center justify-center text-muted-foreground sm:size-9", locked ? "opacity-50" : "cursor-grab active:cursor-grabbing")}>
          <GripVertical aria-hidden strokeWidth={1.5} className="size-4" />
        </div>
        <div className="flex items-center">{buttons}</div>
      </div>
    </motion.li>
  );
}

/**
 * An ordered list changed with Move up and Move down buttons on every row. Works with a
 * keyboard, a screen reader and a thumb, and needs no drag. After a move the focus stays on
 * the same button of the item, so a person can press it again and again. With `draggable`, and
 * fewer than DRAG_LIMIT rows, a row can also be dragged by its handle.
 */
export function SortableList<T>({ items, getId, getLabel, onReorder, renderItem, label, layout = "rows", disabled = false, pending = false, readOnly = false, draggable = false, dragLimit = DRAG_LIMIT, className }: SortableListProps<T>) {
  const list = useRef<HTMLUListElement>(null);
  const focusNext = useRef<{ id: string; by: -1 | 1 } | null>(null);
  const [announcement, setAnnouncement] = useState("");
  // While a row is being dragged the order shown is kept here, and it is reported once, when the drag ends.
  const [shown, setShown] = useState<string[] | null>(null);

  useEffect(() => {
    const target = focusNext.current;
    if (!target || !list.current) return;
    focusNext.current = null;
    const find = (by: number) => list.current?.querySelector<HTMLButtonElement>(`button[data-move-id="${CSS.escape(target.id)}"][data-move-by="${by}"]`);
    const wanted = find(target.by);
    // At the edge the button is disabled, so keep focus on the one that still works.
    (wanted && !wanted.disabled ? wanted : find(-target.by))?.focus();
  }, [items]);

  const move = (index: number, by: -1 | 1) => {
    const item = items[index];
    if (!item || pending) return;
    focusNext.current = { id: getId(item), by };
    setAnnouncement(`${getLabel(item)} moved to position ${index + by + 1} of ${items.length}`);
    onReorder(moveId(items.map(getId), index, by));
  };

  const grid = layout === "tiles";
  const ids = items.map(getId);
  const canDrag = draggable && !readOnly && !disabled && items.length < dragLimit;
  const savedKey = ids.join(" ");
  // Keep the dropped order on screen until the saved order arrives (or the save ends), so the row never flashes back.
  const [seen, setSeen] = useState({ savedKey, pending });
  if (seen.savedKey !== savedKey || seen.pending !== pending) {
    if (seen.savedKey !== savedKey || (seen.pending && !pending)) setShown(null);
    setSeen({ savedKey, pending });
  }
  const finishDrag = () => {
    const next = orderToCommit(shown, ids);
    if (!next || pending) setShown(null);
    if (!next) return;
    if (pending) setAnnouncement("Wait for the save to finish, then move it again.");
    else onReorder(next);
  };
  const dragOver = (self: string, x: number, y: number) => {
    const over = tileUnder(x, y, self);
    if (!over) return;
    setShown((cur) => {
      const base = cur ?? ids;
      const next = moveTo(base, self, over);
      return next.join(" ") === base.join(" ") ? cur : next;
    });
  };
  const ordered = canDrag && shown ? shown.map((id) => items[ids.indexOf(id)]).filter((x): x is T => x !== undefined) : items;
  const listClass = cn(grid ? "grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5" : "divide-y divide-border border border-border", layout === "stacked" && "@container", className);
  const rows = ordered.map((item) => {
    const id = getId(item);
    const index = ids.indexOf(id);
    const name = getLabel(item);
    const boxClass = cn("flex shrink-0 items-center", grid ? "justify-between" : "gap-0.5", layout === "stacked" && "order-first self-end @xl:order-none @xl:self-auto");
    const buttons = (
      <>
        <Button type="button" variant="ghost" size="icon" data-move-id={id} data-move-by={-1} aria-label={`Move ${name} up`} disabled={disabled || index === 0} onClick={() => move(index, -1)} className="size-11 sm:size-9">
          <ArrowUp aria-hidden strokeWidth={1.5} />
        </Button>
        <Button type="button" variant="ghost" size="icon" data-move-id={id} data-move-by={1} aria-label={`Move ${name} down`} disabled={disabled || index === items.length - 1} onClick={() => move(index, 1)} className="size-11 sm:size-9">
          <ArrowDown aria-hidden strokeWidth={1.5} />
        </Button>
      </>
    );
    const rowClass = cn(grid ? "flex min-w-0 flex-col gap-1 border border-border p-2" : layout === "stacked" ? "flex min-w-0 flex-col gap-1 px-3 py-2 @xl:flex-row @xl:items-center @xl:gap-3 @xl:px-4" : "flex min-w-0 items-center gap-3 px-3 py-2 sm:px-4");
    const content = <div className="min-w-0 flex-1">{renderItem(item, index)}</div>;
    if (canDrag && grid) {
      return (
        <DragTile key={id} id={id} className={rowClass} locked={pending} onDragOver={dragOver} onDragEnd={finishDrag} boxClass={boxClass} buttons={buttons}>
          {content}
        </DragTile>
      );
    }
    if (canDrag) {
      return (
        <DragRow key={id} id={id} className={rowClass} locked={pending} onDragEnd={finishDrag} boxClass={boxClass} buttons={buttons}>
          {content}
        </DragRow>
      );
    }
    return (
      <li key={id} className={rowClass}>
        {content}
        {readOnly ? null : <div className={boxClass}>{buttons}</div>}
      </li>
    );
  });
  return (
    <>
      {canDrag && grid ? (
        <ul ref={list} aria-label={label} aria-busy={pending || undefined} className={cn(listClass, "relative")}>
          <AnimatePresence initial={false} mode="popLayout">
            {rows}
          </AnimatePresence>
        </ul>
      ) : canDrag ? (
        <Reorder.Group as="ul" axis="y" values={shown ?? ids} onReorder={setShown} ref={list} aria-label={label} aria-busy={pending || undefined} className={listClass}>
          {rows}
        </Reorder.Group>
      ) : (
        <ul ref={list} aria-label={label} aria-busy={pending || undefined} className={listClass}>
          {rows}
        </ul>
      )}
      <p role="status" aria-live="polite" className="sr-only">
        {announcement}
      </p>
    </>
  );
}
