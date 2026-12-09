"use client";

import { X } from "lucide-react";
import type { ReactNode } from "react";

import type { CodeTarget } from "../api/discounts";
import { savingWords } from "../lib/discount";

type Props = {
  targets: CodeTarget[];
  label: string;
  /** What sits at the end of a row, such as the price with the saving. */
  end?: (t: CodeTarget) => ReactNode;
  /** Makes each name a button, such as finding the product on the board. */
  onFind?: (t: CodeTarget) => void;
  /** Takes a product off the code, so one no longer on the board (gone from Products) can still be removed. */
  onRemove?: (t: CodeTarget) => void;
  /** The server's refusals, by field: targets.2 lands on the third row. */
  errors?: Record<string, string>;
};

/** A code's products, each with its own saving: the board's panel, the made page and the code's sheet. */
export function SavingsList({ targets, label, end, onFind, onRemove, errors }: Props) {
  return (
    <ul className="grid border-t border-border" aria-label={label}>
      {targets.map((t, i) => {
        const name = `${t.product_name || "A product"}${t.variant_id ? `, ${t.variant_label}` : ""}`;
        const error = errors?.[`targets.${i}`];
        return (
          <li key={`${t.product_id}:${t.variant_id}`} className="flex min-h-11 items-center justify-between gap-3 border-b border-border py-2 text-sm sm:min-h-9">
            <span className="grid min-w-0">
              {onFind ? (
                <button type="button" onClick={() => onFind(t)} aria-label={`Show ${name} on the board`}
                  className="truncate text-left text-foreground underline-offset-4 outline-none hover:underline focus-visible:underline">
                  {name}
                </button>
              ) : (
                <span className="truncate text-foreground">{name}</span>
              )}
              <span className="text-xs text-muted-foreground">{savingWords(t)}</span>
              {error ? <span role="alert" className="text-xs text-danger">{error}</span> : null}
            </span>
            <span className="flex shrink-0 items-center gap-1">
              {end?.(t)}
              {onRemove ? (
                <button type="button" onClick={() => onRemove(t)} aria-label={`Take ${name} off the code`}
                  className="-mr-2 grid size-11 place-items-center text-muted-foreground outline-none transition-colors duration-150 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring sm:size-9">
                  <X aria-hidden strokeWidth={1.5} className="size-4" />
                </button>
              ) : null}
            </span>
          </li>
        );
      })}
    </ul>
  );
}
