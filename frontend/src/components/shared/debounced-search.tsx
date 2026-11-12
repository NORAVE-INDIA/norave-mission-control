"use client";

import { Search, X } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";

import { Input } from "@/components/ui/input";

type DebouncedSearchProps = {
  /** What the page address says right now. */
  value: string;
  onCommit: (value: string) => void;
  label: string;
  placeholder?: string;
  /** Wait for a pause in typing this long before searching. */
  delay?: number;
  className?: string;
};

/** A search box that waits for a pause in typing. Back, clear and reload keep it in step with the address. */
export function DebouncedSearch({ value, onCommit, label, placeholder, delay = 300, className }: DebouncedSearchProps) {
  const id = useId();
  // What is typed until the search runs. null means "show what the address says".
  const [draft, setDraft] = useState<string | null>(null);
  // The last value this box sent to the address (or saw there), already trimmed.
  const committed = useRef(value);
  // Held in a ref so a parent render with a new function never restarts the timer.
  const commitRef = useRef(onCommit);
  useEffect(() => {
    commitRef.current = onCommit;
  });
  const text = draft ?? value;

  // The address changed. If it is only catching up with our own search, keep every typed character.
  // If it changed on its own (back, clear, reload) and nothing newer is typed, show it.
  useEffect(() => {
    if (value === committed.current) return;
    const last = committed.current;
    committed.current = value;
    setDraft((d) => (d === null || d.trim() === last ? null : d));
  }, [value]);

  useEffect(() => {
    if (draft === null) return;
    const next = draft.trim();
    if (next === committed.current) return;
    const t = setTimeout(() => {
      committed.current = next;
      commitRef.current(next);
    }, delay);
    return () => clearTimeout(t);
  }, [draft, delay]);

  return (
    <div role="search" className={className}>
      <label htmlFor={id} className="sr-only">
        {label}
      </label>
      <div className="relative">
        <Search aria-hidden strokeWidth={1.5} className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          id={id}
          type="search"
          value={text}
          onChange={(e) => setDraft(e.target.value)}
          placeholder={placeholder}
          autoComplete="off"
          enterKeyHint="search"
          className="h-11 pr-11 pl-9 text-base sm:h-9 sm:text-sm [&::-webkit-search-cancel-button]:hidden"
        />
        {text ? (
          <button
            type="button"
            aria-label="Clear search"
            onClick={() => {
              setDraft("");
              committed.current = "";
              commitRef.current("");
            }}
            className="absolute top-1/2 right-0 flex size-11 -translate-y-1/2 items-center justify-center text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground sm:size-9"
          >
            <X aria-hidden strokeWidth={1.5} className="size-4" />
          </button>
        ) : null}
      </div>
    </div>
  );
}
