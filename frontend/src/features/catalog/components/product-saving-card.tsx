"use client";

import { Check, Images, IndianRupee, Percent } from "lucide-react";
import { memo, useId } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { Input } from "@/components/ui/input";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import type { CodeTarget } from "../api/discounts";
import { priceWithSaving } from "../lib/discount";
import { MAX, type Saving, nextSaving, shown, whole } from "../lib/discount-draft";
import type { Group } from "./pick-sizes-dialog";

const KINDS = [
  { value: "percent", label: "Percent", icon: Percent },
  { value: "flat", label: "Rupees", icon: IndianRupee },
] as const;
const PICKS: Record<Saving["kind"], number[]> = { percent: [10, 15, 20], flat: [200, 500, 1000] };

/** A product's lowest price today, 0 when none of its sizes has one. */
export function fromPrice(g: Group): number {
  const prices = g.sizes.map((s) => s.price_paise).filter((p) => p > 0);
  return prices.length ? Math.min(...prices) : 0;
}

type Props = {
  group: Group;
  /** This product on the code with its own saving, or undefined while it is not on it. */
  on: CodeTarget | undefined;
  locked: boolean;
  error?: string;
  onToggle: (g: Group) => void;
  /** The product's whole saving after a change. */
  onSet: (productId: string, s: Saving) => void;
};

/**
 * One product on the board (owner, 9 Dec 2026): its photo, name and price. A tap puts it on the code; its own saving
 * then opens under it, a percent or rupees off each piece, with the price a shopper pays beside the old one.
 */
export const ProductSavingCard = memo(function ProductSavingCard({ group: g, on, locked, error, onToggle, onSet }: Props) {
  const id = useId();
  const price = fromPrice(g);
  const many = new Set(g.sizes.map((s) => s.price_paise)).size > 1;
  const saving: Saving = { kind: on?.kind ?? "percent", value: on?.value ?? 0 };
  const after = price > 0 && on ? priceWithSaving(saving, price) : 0;
  return (
    <li className={cn("flex flex-col border bg-background transition-colors duration-150", on ? "border-foreground" : "border-border", error && "border-danger")}>
      <button
        type="button"
        aria-pressed={Boolean(on)}
        disabled={locked}
        onClick={() => onToggle(g)}
        className="group grid gap-2 p-2 text-left outline-none transition-transform duration-150 ease-out active:scale-[0.98] focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed motion-reduce:active:scale-100"
      >
        <span className="relative grid aspect-square place-items-center overflow-hidden bg-surface-strong">
          {g.thumb_url ? (
            // Served from the media bucket, already resized.
            // eslint-disable-next-line @next/next/no-img-element
            <img src={g.thumb_url} alt="" width={320} height={320} loading="lazy" decoding="async" className="size-full object-cover transition-opacity duration-150 group-hover:opacity-90" />
          ) : (
            <Images aria-hidden strokeWidth={1.25} className="size-6 text-muted-foreground" />
          )}
          <span aria-hidden className={cn("absolute top-2 right-2 grid size-6 place-items-center border transition-colors duration-150", on ? "border-foreground bg-foreground text-background" : "border-border bg-background/80")}>
            {on ? <Check strokeWidth={2.5} className="size-3.5" /> : null}
          </span>
        </span>
        <span className="grid gap-0.5 px-1">
          <span className="line-clamp-2 text-sm font-medium break-words text-foreground">{g.product_name}</span>
          <span className="text-xs text-muted-foreground tabular-nums">
            {price > 0 ? (
              on && after < price ? (
                <>
                  <s className="mr-1.5">{formatPaise(price)}</s>
                  <span className="text-foreground">{formatPaise(after)}</span>
                </>
              ) : (
                `${many ? "From " : ""}${formatPaise(price)}`
              )
            ) : (
              "No price yet"
            )}
          </span>
        </span>
      </button>
      {on ? (
        <div className="@container grid gap-2 border-t border-border p-2">
          <ChoiceToggle label={`What ${g.product_name} gets`} options={KINDS} value={saving.kind} disabled={locked} onChange={(k) => onSet(g.product_id, nextSaving(saving, { kind: k }))} className="grid-cols-1 @[15rem]:grid-cols-2" itemClassName="min-h-11 px-2 py-1 sm:min-h-9" />
          <div className="flex items-center gap-1.5">
            <label htmlFor={`${id}-v`} className="sr-only">
              {saving.kind === "percent" ? `Percent off ${g.product_name}` : `Rupees off each ${g.product_name}`}
            </label>
            <span className="relative flex-1">
              {saving.kind === "flat" ? <span aria-hidden className="pointer-events-none absolute inset-y-0 left-2.5 grid place-items-center text-sm text-muted-foreground">₹</span> : null}
              <Input
                id={`${id}-v`}
                inputMode="numeric"
                autoComplete="off"
                disabled={locked}
                aria-invalid={Boolean(error) || undefined}
                value={shown(saving.value)}
                onChange={(e) => onSet(g.product_id, { ...saving, value: whole(e.target.value, saving.kind === "percent" ? MAX.percent : MAX.flat) })}
                className={cn("h-11 tabular-nums sm:h-9", saving.kind === "flat" ? "pl-6" : "pr-7")}
              />
              {saving.kind === "percent" ? <span aria-hidden className="pointer-events-none absolute inset-y-0 right-2.5 grid place-items-center text-sm text-muted-foreground">%</span> : null}
            </span>
          </div>
          <div className="flex gap-1" role="group" aria-label={`Quick amounts for ${g.product_name}`}>
            {PICKS[saving.kind].map((n) => (
              <button
                key={n}
                type="button"
                disabled={locked}
                aria-pressed={saving.value === n}
                onClick={() => onSet(g.product_id, { ...saving, value: n })}
                className={cn(
                  "min-h-11 flex-1 border px-1 text-xs tabular-nums outline-none transition-[background-color,color,transform] duration-150 ease-out active:scale-[0.97] focus-visible:ring-2 focus-visible:ring-ring sm:min-h-8 motion-reduce:active:scale-100",
                  saving.value === n ? "border-foreground bg-foreground text-background" : "border-border hover:bg-surface",
                )}
              >
                {saving.kind === "percent" ? `${n}%` : formatPaise(n * 100)}
              </button>
            ))}
          </div>
          {error ? (
            <p role="alert" className="text-xs text-danger">
              {error}
            </p>
          ) : saving.kind === "flat" && price > 0 && saving.value * 100 >= price ? (
            <p className="text-xs text-muted-foreground">More than its price, so a piece is ₹1.</p>
          ) : null}
        </div>
      ) : null}
    </li>
  );
});
