"use client";

import { X } from "lucide-react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";

import { ANYONE, type BoardFilters, type GroupBy, type PersonOption, type SortKey } from "../lib/board-filters";

const SORTS: { value: SortKey; label: string }[] = [
  { value: "due", label: "Due day first" },
  { value: "newest", label: "Newest moved" },
  { value: "alpha", label: "A to Z" },
];
const GROUPS: { value: GroupBy; label: string }[] = [
  { value: "none", label: "One board" },
  { value: "person", label: "A row per person" },
];

type Props = {
  filters: BoardFilters;
  people: PersonOption[];
  me: string;
  total: number;
  shown: number;
  onChange: (next: Partial<BoardFilters>) => void;
  onClear: () => void;
};

/** The board's toolbar, after Velocity's: how many cards, search, who they are for, rows per person and the order. */
export function BoardToolbar({ filters, people, me, total, shown, onChange, onClear }: Props) {
  const filtered = filters.q.trim() !== "" || filters.forId !== "";
  const forItems = [
    { value: "", label: "Everyone" },
    ...(me ? [{ value: me, label: "For me" }] : []),
    ...people.filter((p) => p.id !== me).map((p) => ({ value: p.id, label: p.id === ANYONE ? "For anyone" : p.name, description: `${p.count} ${p.count === 1 ? "card" : "cards"}` })),
  ];
  return (
    <div className="mb-4 grid gap-3">
      <p className="text-xs text-muted-foreground tabular-nums" aria-live="polite">
        {filtered ? `${shown} of ${total} ${total === 1 ? "card" : "cards"}` : `${total} ${total === 1 ? "card" : "cards"}`}
      </p>
      <div className="grid grid-cols-2 gap-3 md:grid-cols-[minmax(0,1fr)_12rem_12rem_11rem_auto] md:items-end">
        <DebouncedSearch value={filters.q} onCommit={(q) => onChange({ q })} label="Search the board" placeholder="What needs doing, or a word in the note" className="col-span-2 min-w-0 md:col-span-1" />
        <PxSelect label="For" value={filters.forId} onChange={(forId) => onChange({ forId })} items={forItems} className="h-11 sm:h-9" />
        <PxSelect label="Show" value={filters.group} onChange={(g) => onChange({ group: g as GroupBy })} items={GROUPS} className="h-11 sm:h-9" />
        <PxSelect label="Order" value={filters.sort} onChange={(s) => onChange({ sort: s as SortKey })} items={SORTS} className="h-11 sm:h-9" />
        {filtered ? (
          <Button type="button" variant="ghost" className="col-span-2 h-11 w-fit gap-2 sm:h-9 md:col-span-1" onClick={onClear}>
            <X aria-hidden strokeWidth={1.5} />
            Clear
          </Button>
        ) : null}
      </div>
    </div>
  );
}
