import { memo } from "react";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

export type Column<T> = {
  id: string;
  header: string;
  cell: (row: T) => React.ReactNode;
  className?: string;
};

type EntityTableProps<T> = {
  columns: Column<T>[];
  rows: T[];
  rowKey: (row: T) => string;
  /** What each row looks like as a card on phones (under 768 px). */
  renderCard: (row: T) => React.ReactNode;
  /** Names the table for screen readers. */
  label: string;
  className?: string;
  /** Makes a whole table row clickable with the mouse. Keyboard users still reach the row's own link or button. */
  onRowClick?: (row: T) => void;
};

type RowProps<T> = { row: T; columns: Column<T>[]; onRowClick?: (row: T) => void };

function RowInner<T>({ row, columns, onRowClick }: RowProps<T>) {
  return (
    <tr
      className={cn("border-b border-border last:border-b-0 hover:bg-surface", onRowClick && "cursor-pointer")}
      onClick={
        onRowClick
          ? (e) => {
              // A click on the row's own link or button does its own thing.
              if (!(e.target as Element).closest("a, button, input, [role=menuitem]")) onRowClick(row);
            }
          : undefined
      }
    >
      {columns.map((c) => (
        <td key={c.id} className={cn("px-4 py-3 align-middle sm:px-5", c.className)}>
          {c.cell(row)}
        </td>
      ))}
    </tr>
  );
}
const Row = memo(RowInner) as typeof RowInner;

/** A table from 768 px up, a list of cards on phones. Rows are memoised. */
export function EntityTable<T>({ columns, rows, rowKey, renderCard, label, className, onRowClick }: EntityTableProps<T>) {
  return (
    <div className={className}>
      <div className="hidden overflow-x-auto md:block">
        <table className="w-full min-w-[40rem] border-collapse text-sm">
          <caption className="sr-only">{label}</caption>
          <thead>
            <tr className="border-b border-border">
              {columns.map((c) => (
                <th key={c.id} scope="col" className={cn("tracking-label px-4 py-2.5 text-left text-[0.65rem] font-medium uppercase text-muted-foreground sm:px-5", c.className)}>
                  {c.header}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <Row key={rowKey(row)} row={row} columns={columns} onRowClick={onRowClick} />
            ))}
          </tbody>
        </table>
      </div>
      <ul aria-label={label} className="divide-y divide-border md:hidden">
        {rows.map((row) => (
          <li key={rowKey(row)} className="px-4 py-4">
            {renderCard(row)}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Loading state that mirrors EntityTable: header, rows with varied widths, and cards on phones. */
export function EntityTableSkeleton({ columns, rows = 6 }: { columns: number; rows?: number }) {
  return (
    <div aria-busy aria-label="Loading">
      <div className="hidden md:block">
        <div className="flex gap-6 border-b border-border px-5 py-3">
          {Array.from({ length: columns }, (_, c) => (
            <Skeleton key={c} className="h-3 flex-1" />
          ))}
        </div>
        {Array.from({ length: rows }, (_, r) => (
          <div key={r} className="flex gap-6 border-b border-border px-5 py-4 last:border-b-0">
            {Array.from({ length: columns }, (_, c) => (
              <div key={c} className="flex-1">
                <Skeleton className={cn("h-4", skeletonWidth(r + c))} />
              </div>
            ))}
          </div>
        ))}
      </div>
      <div className="divide-y divide-border md:hidden">
        {Array.from({ length: rows }, (_, r) => (
          <div key={r} className="flex flex-col gap-2.5 px-4 py-4">
            <Skeleton className={cn("h-4", skeletonWidth(r))} />
            <Skeleton className={cn("h-3", skeletonWidth(r + 2))} />
            <Skeleton className={cn("h-3", skeletonWidth(r + 4))} />
          </div>
        ))}
      </div>
    </div>
  );
}
