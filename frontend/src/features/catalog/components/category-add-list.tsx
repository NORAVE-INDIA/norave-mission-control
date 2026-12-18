"use client";

import { Layers, Search } from "lucide-react";
import { useState } from "react";

import { Input } from "@/components/ui/input";

type Category = { id: string; name: string; status: string };

type Props<C extends Category> = {
  items: C[];
  onAdd: (c: C) => void;
  /** Said when there is no category to offer. */
  empty: string;
};

/** A list of categories to tap, with a search when there are many. Used by a product's Where it shows panel and the products list's Add to a category. */
export function CategoryAddList<C extends Category>({ items, onAdd, empty }: Props<C>) {
  const [q, setQ] = useState("");
  const shown = items.filter((c) => c.name.toLowerCase().includes(q.trim().toLowerCase()));
  return (
    <div className="grid gap-3">
      {items.length > 6 ? (
        <div className="relative">
          <Search aria-hidden strokeWidth={1.5} className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input aria-label="Search the categories" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search the categories" autoComplete="off" className="h-11 pl-9 text-base sm:h-9 sm:text-sm" />
        </div>
      ) : null}
      {shown.length === 0 ? (
        <p className="text-sm text-muted-foreground">{items.length === 0 ? empty : "No category is called that."}</p>
      ) : (
        <ul className="-mx-4 divide-y divide-border">
          {shown.map((c) => (
            <li key={c.id}>
              <button type="button" onClick={() => onAdd(c)} className="flex min-h-11 w-full items-center gap-3 px-4 py-2 text-left text-sm text-foreground outline-none transition-colors duration-150 hover:bg-surface focus-visible:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset">
                <Layers aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground" />
                <span className="min-w-0 flex-1 truncate">{c.name}</span>
                {c.status === "draft" ? <span className="shrink-0 text-xs text-muted-foreground">Not on the store yet</span> : null}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
