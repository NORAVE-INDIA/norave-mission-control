"use client";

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
};

/** A code's products, each with its own saving: the board's panel, the made page and the code's sheet. */
export function SavingsList({ targets, label, end, onFind }: Props) {
  return (
    <ul className="grid border-t border-border" aria-label={label}>
      {targets.map((t) => {
        const name = `${t.product_name || "A product"}${t.variant_id ? `, ${t.variant_label}` : ""}`;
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
            </span>
            {end?.(t)}
          </li>
        );
      })}
    </ul>
  );
}
