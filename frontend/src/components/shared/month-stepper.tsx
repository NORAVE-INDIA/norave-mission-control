"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";

import { Button } from "@/components/ui/button";
import { monthLabel, shiftMonth, thisMonth } from "@/lib/month";

/**
 * A month at a time (Expenses, Razorpay payouts, the campaign calendar): the month before, the month shown, the month
 * after (never past this month, in IST, unless future is set), and "This month" when another is shown. onChange("")
 * goes back to this month.
 */
export function MonthStepper({ month, onChange, className, future = false }: { month: string; onChange: (month: string) => void; className?: string; future?: boolean }) {
  const now = thisMonth();
  return (
    <div className={className ?? "mb-4 flex items-center gap-2"}>
      <Button type="button" variant="outline" className="size-11 sm:size-9" aria-label="The month before" onClick={() => onChange(shiftMonth(month, -1))}>
        <ChevronLeft aria-hidden strokeWidth={1.5} />
      </Button>
      <p className="min-w-40 text-center font-display text-lg" aria-live="polite">
        {monthLabel(month)}
      </p>
      <Button type="button" variant="outline" className="size-11 sm:size-9" aria-label="The month after" disabled={!future && month >= now} onClick={() => onChange(shiftMonth(month, 1))}>
        <ChevronRight aria-hidden strokeWidth={1.5} />
      </Button>
      {month !== now ? (
        <Button type="button" variant="link" className="h-11 px-2 sm:h-9" onClick={() => onChange("")}>
          This month
        </Button>
      ) : null}
    </div>
  );
}
