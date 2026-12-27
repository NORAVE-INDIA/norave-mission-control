"use client";

import Link from "next/link";

import { Skeleton } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type Journey, NO_SWITCH, useJourneys } from "../api/journeys";

/** Which helpful emails are off, in a line: "3 of 9 are off: Batch opening, Win back, Checkout left behind". */
export function journeysText(items: readonly Pick<Journey, "title" | "on">[]): string {
  const off = items.filter((j) => !j.on);
  if (off.length === 0) return `All ${items.length} are on`;
  return `${off.length} of ${items.length} ${off.length === 1 ? "is" : "are"} off: ${off.map((j) => j.title).join(", ")}`;
}

/** Helpful emails as one line on the dashboard (G5), so one left off is seen. Shown to people who see campaigns. */
export function JourneysLine() {
  const { can } = useSession();
  return can("campaigns.view") ? <Line /> : null;
}

function Line() {
  const { data, error } = useJourneys();
  const off = data?.items.some((j) => !j.on);
  return (
    <section id="helpful-emails" aria-labelledby="helpful-emails-title" className="flex scroll-mt-20 flex-wrap items-center gap-x-4 gap-y-2 border border-border p-4 sm:px-5">
      <h3 id="helpful-emails-title" className="text-[0.65rem] tracking-label text-muted-foreground uppercase">
        Helpful emails
      </h3>
      <div className="order-last min-w-0 basis-full text-sm sm:order-none sm:basis-0 sm:flex-1">
        {data ? (
          <>
            <p className="flex items-baseline gap-2 text-foreground">
              <span aria-hidden className={cn("size-1.5 shrink-0 -translate-y-0.5 rounded-full", off ? "bg-muted-foreground" : "bg-success")} />
              {journeysText(data.items)}
            </p>
            {off && !data.can_switch ? <p className="mt-1 pl-3.5 text-xs text-muted-foreground">{NO_SWITCH}</p> : null}
          </>
        ) : error ? (
          <p role="alert" className="text-danger">{errorMessage(error)}</p>
        ) : (
          <Skeleton className="h-4 w-56 max-w-full" />
        )}
      </div>
      <Link href="/campaigns?tab=journeys" className="ml-auto inline-flex min-h-11 items-center text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-9">
        Open Journeys
      </Link>
    </section>
  );
}
