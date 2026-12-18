import type { LucideIcon } from "lucide-react";
import Link from "next/link";

import { TitleIcon } from "@/components/shared/title-icon";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import { CountUp } from "./count-up";

/** `href` opens the list the number is counted from. */
export type Stat = { label: string; icon: LucideIcon; value: number | undefined; format?: (n: number) => string; href?: string };

/** A row of number cards at the top of a visits screen: the label, then the number (a skeleton while it loads). */
export function StatStrip({ items }: { items: Stat[] }) {
  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 sm:gap-4">
      {items.map((t) => {
        const box = "flex min-w-0 flex-col gap-3 border border-border bg-background p-4 sm:p-5";
        const body = (
          <>
            <p className="flex items-center gap-2 tracking-label text-[0.65rem] uppercase text-muted-foreground">
              <TitleIcon icon={t.icon} />
              {t.label}
            </p>
            {t.value === undefined ? (
              <Skeleton className="h-7 w-20" />
            ) : t.format ? (
              <p className="font-display text-3xl leading-none text-foreground tabular-nums">{t.format(t.value)}</p>
            ) : (
              <CountUp value={t.value} className="font-display text-3xl leading-none text-foreground tabular-nums" />
            )}
          </>
        );
        return t.href ? (
          <Link key={t.label} href={t.href} className={cn(box, "transition-colors duration-150 hover:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none")}>
            {body}
          </Link>
        ) : (
          <div key={t.label} className={box}>
            {body}
          </div>
        );
      })}
    </div>
  );
}
