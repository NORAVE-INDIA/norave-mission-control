import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import type { LookPin } from "../api/looks";

type Props = { pin: Pick<LookPin, "name" | "price_paise" | "mrp_paise">; className?: string };

/** The small card a pin shows, with the product's name and price like the store will. */
export function LookPinCard({ pin, className }: Props) {
  const { price_paise: price, mrp_paise: mrp } = pin;
  return (
    <span className={cn("pointer-events-none flex w-max max-w-44 flex-col border border-border bg-background px-2.5 py-1.5 text-left shadow-sm", className)}>
      <span className="truncate text-xs font-medium text-foreground">{pin.name}</span>
      {price !== null ? (
        <span className="text-xs text-muted-foreground tabular-nums">
          {formatPaise(price)}
          {mrp !== null && mrp > price ? <s className="ml-1.5 opacity-70">{formatPaise(mrp)}</s> : null}
        </span>
      ) : (
        <span className="text-xs text-muted-foreground">No price yet</span>
      )}
    </span>
  );
}
