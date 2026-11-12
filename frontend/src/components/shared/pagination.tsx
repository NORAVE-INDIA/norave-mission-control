"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

export const PAGE_SIZES = [10, 20, 50, 100] as const;
export type PageSize = (typeof PAGE_SIZES)[number];

const SIZE_ITEMS = PAGE_SIZES.map((n) => ({ value: String(n), label: `${n} per page` }));

type PaginationProps = {
  page: number;
  size: number;
  total: number;
  onPageChange: (page: number) => void;
  onSizeChange: (size: PageSize) => void;
};

export function pageCount(total: number, size: number): number {
  return Math.max(1, Math.ceil(total / size));
}

/** "Showing 21 to 40 of 134", previous and next, and the page size picker (10, 20, 50, 100). */
export function Pagination({ page, size, total, onPageChange, onSizeChange }: PaginationProps) {
  const pages = pageCount(total, size);
  const from = total === 0 ? 0 : (page - 1) * size + 1;
  const to = Math.min(total, page * size);

  return (
    <nav aria-label="Pages" className="flex flex-col gap-3 border-t border-border px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-5">
      <p className="text-xs text-muted-foreground tabular-nums" aria-live="polite">
        {total === 0 ? "Nothing to show" : `Showing ${from} to ${to} of ${total}`}
      </p>
      <div className="flex items-center justify-between gap-2 sm:justify-end">
        <Select
          value={String(size)}
          items={SIZE_ITEMS}
          onValueChange={(v) => {
            if (v) onSizeChange(Number(v) as PageSize);
          }}
        >
          <SelectTrigger aria-label="Rows per page" className="h-11 min-w-32 sm:h-9">
            <SelectValue />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false} className="min-w-36">
            {SIZE_ITEMS.map((i) => (
              <SelectItem key={i.value} value={i.value} className="min-h-9">
                {i.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <div className="flex items-center gap-1">
          <Button variant="outline" size="icon" aria-label="Previous page" disabled={page <= 1} onClick={() => onPageChange(page - 1)} className="size-11 sm:size-9">
            <ChevronLeft aria-hidden strokeWidth={1.5} />
          </Button>
          <span className="min-w-16 text-center text-xs text-muted-foreground tabular-nums">
            {page} of {pages}
          </span>
          <Button variant="outline" size="icon" aria-label="Next page" disabled={page >= pages} onClick={() => onPageChange(page + 1)} className="size-11 sm:size-9">
            <ChevronRight aria-hidden strokeWidth={1.5} />
          </Button>
        </div>
      </div>
    </nav>
  );
}
