import { Skeleton } from "@/components/ui/skeleton";

import { CountUp } from "./count-up";

export type Stat = { label: string; value: number | undefined; format?: (n: number) => string };

/** A row of number cards at the top of a visits screen: the label, then the number (a skeleton while it loads). */
export function StatStrip({ items }: { items: Stat[] }) {
  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 sm:gap-4">
      {items.map((t) => (
        <div key={t.label} className="flex min-w-0 flex-col gap-3 border border-border bg-background p-4 sm:p-5">
          <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">{t.label}</p>
          {t.value === undefined ? (
            <Skeleton className="h-7 w-20" />
          ) : t.format ? (
            <p className="font-display text-3xl leading-none text-foreground tabular-nums">{t.format(t.value)}</p>
          ) : (
            <CountUp value={t.value} className="font-display text-3xl leading-none text-foreground tabular-nums" />
          )}
        </div>
      ))}
    </div>
  );
}
