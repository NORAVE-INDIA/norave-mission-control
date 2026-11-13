"use client";

import { ArrowDown, ArrowUp } from "lucide-react";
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
  className?: string;
};

/**
 * An ordered list changed with Move up and Move down buttons on every row. Works with a
 * keyboard, a screen reader and a thumb, and needs no drag. After a move the focus stays on
 * the same button of the item, so a person can press it again and again.
 */
export function SortableList<T>({ items, getId, getLabel, onReorder, renderItem, label, layout = "rows", disabled = false, pending = false, readOnly = false, className }: SortableListProps<T>) {
  const list = useRef<HTMLUListElement>(null);
  const focusNext = useRef<{ id: string; by: -1 | 1 } | null>(null);
  const [announcement, setAnnouncement] = useState("");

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
  return (
    <>
      <ul ref={list} aria-label={label} aria-busy={pending || undefined} className={cn(grid ? "grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5" : "divide-y divide-border border border-border", layout === "stacked" && "@container", className)}>
        {items.map((item, index) => {
          const id = getId(item);
          const name = getLabel(item);
          const buttons = (
            <div className={cn("flex shrink-0 items-center", grid ? "justify-between" : "gap-0.5", layout === "stacked" && "order-first self-end @xl:order-none @xl:self-auto")}>
              <Button type="button" variant="ghost" size="icon" data-move-id={id} data-move-by={-1} aria-label={`Move ${name} up`} disabled={disabled || index === 0} onClick={() => move(index, -1)} className="size-11 sm:size-9">
                <ArrowUp aria-hidden strokeWidth={1.5} />
              </Button>
              <Button type="button" variant="ghost" size="icon" data-move-id={id} data-move-by={1} aria-label={`Move ${name} down`} disabled={disabled || index === items.length - 1} onClick={() => move(index, 1)} className="size-11 sm:size-9">
                <ArrowDown aria-hidden strokeWidth={1.5} />
              </Button>
            </div>
          );
          return (
            <li key={id} className={cn(grid ? "flex min-w-0 flex-col gap-1 border border-border p-2" : layout === "stacked" ? "flex min-w-0 flex-col gap-1 px-3 py-2 @xl:flex-row @xl:items-center @xl:gap-3 @xl:px-4" : "flex min-w-0 items-center gap-3 px-3 py-2 sm:px-4")}>
              <div className="min-w-0 flex-1">{renderItem(item, index)}</div>
              {readOnly ? null : buttons}
            </li>
          );
        })}
      </ul>
      <p role="status" aria-live="polite" className="sr-only">
        {announcement}
      </p>
    </>
  );
}
