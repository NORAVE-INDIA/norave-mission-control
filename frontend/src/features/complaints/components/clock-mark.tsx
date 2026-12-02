import { cn } from "@/lib/utils";

import type { TicketRow } from "../api/schemas";

/** The month's clock as a small mark: quiet while there is time, amber at three weeks, red at four, grey once closed. */
export function ClockMark({ ticket, className }: { ticket: Pick<TicketRow, "clock" | "days">; className?: string }) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-sm border px-1.5 py-0.5 text-xs whitespace-nowrap tabular-nums",
        ticket.clock === "red" && "border-danger text-danger",
        ticket.clock === "amber" && "border-warning text-warning",
        ticket.clock === "green" && "border-border text-foreground",
        ticket.clock === "closed" && "border-border text-muted-foreground",
        className,
      )}
    >
      Day {ticket.days}
    </span>
  );
}
