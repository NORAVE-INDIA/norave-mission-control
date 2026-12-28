"use client";

import { NewsPart } from "@/features/news/components/news-bits";
import { ChartColumn, Phone } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { DownloadMenu } from "@/components/shared/download-menu";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { DateRangeField } from "@/features/visits/components/date-range-field";
import { addDays, todayIst, type Range } from "@/features/visits/lib/visits";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";
import { cn } from "@/lib/utils";

import { useDownloadList, useListDays, useMarkTold } from "../api/hooks";
import type { ListRow } from "../api/schemas";
import { barWidths, listValue, markedText, phoneText, toldText, untoldText } from "../lib/people";

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="grid gap-0.5">
      <dt className="tracking-label text-[0.65rem] uppercase text-muted-foreground">{label}</dt>
      <dd className="text-sm text-foreground tabular-nums">{value}</dd>
    </div>
  );
}

export function DaysSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-3">
      {Array.from({ length: 6 }, (_, i) => (
        <div key={i} className="grid grid-cols-[5.5rem_1fr_2rem] items-center gap-3">
          <Skeleton className="h-3 w-full" />
          <Skeleton className={`h-2 ${skeletonWidth(i)}`} />
          <Skeleton className="h-3 w-6" />
        </div>
      ))}
    </div>
  );
}

function DayBars({ days }: { days: { day: string; joins: number }[] }) {
  const widths = barWidths(days);
  return (
    <ol aria-label="Joins per day" className="grid gap-2">
      {days.map((d, i) => (
        <li key={d.day} className="grid grid-cols-[5.5rem_1fr_2rem] items-center gap-3 text-xs">
          <span className="whitespace-nowrap text-muted-foreground tabular-nums">{formatDateIst(new Date(`${d.day}T00:00:00+05:30`))}</span>
          <progress aria-hidden value={widths[i]} max={100} className="h-2 w-full appearance-none overflow-hidden bg-surface [&::-moz-progress-bar]:bg-foreground [&::-webkit-progress-bar]:bg-surface [&::-webkit-progress-value]:bg-foreground" />
          <span className="text-right text-foreground tabular-nums">{d.joins}</span>
        </li>
      ))}
    </ol>
  );
}

/** One list: its numbers, joins per day for the days chosen, and the actions for owners and admins. */
export function ListSheet({ list, onClose }: { list: ListRow | null; onClose: () => void }) {
  const { can } = useSession();
  const [range, setRange] = useState<Range>(() => ({ from: addDays(todayIst(), -29), to: todayIst() }));
  const [asking, setAsking] = useState(false);
  const [done, showDone] = useTransientMessage(6000);
  const days = useListDays(list?.kind ?? null, list?.id ?? null, range.from, range.to);
  const download = useDownloadList(list?.kind ?? "product", list?.id ?? "");
  const told = useMarkTold(list?.kind ?? "product", list?.id ?? "");
  const manage = can("people.manage");
  // Every new batch has no told date: it is downloaded afresh each time a batch opens.
  const batch = list?.kind === "batch";

  return (
    <>
      <DetailSheet
        open={list !== null}
        onOpenChange={(o) => !o && onClose()}
        title={list?.name ?? "List"}
        description={list ? (batch ? "Download it each time a batch opens" : untoldText(list.untold)) : undefined}
        footer={
          list ? (
            <>
              {manage ? (
                <DownloadMenu label="Download the list" pending={download.isPending} className="h-11 gap-2 px-4 sm:h-9" onPick={(format) => download.mutate(format)} />
              ) : null}
              {manage && !batch ? (
                <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={list.untold === 0} onClick={() => { told.reset(); setAsking(true); }}>
                  Mark as told
                </Button>
              ) : null}
              <Link href={`/people?list=${encodeURIComponent(listValue(list))}`} className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4 sm:h-9")}>
                See the people
              </Link>
            </>
          ) : undefined
        }
      >
        {list ? (
          <>
            <dl className="grid grid-cols-2 gap-x-4 gap-y-4 border-b border-border p-4 sm:grid-cols-3 sm:p-5">
              <Stat label="People" value={String(list.people)} />
              <Stat label="Agreed to be told" value={String(list.agreed)} />
              <Stat label="Joined today" value={String(list.today)} />
              <Stat label="Last 7 days" value={String(list.week)} />
              {batch ? null : <Stat label="Not told yet" value={String(list.untold)} />}
              {batch ? null : <Stat label="Last told" value={toldText(list.last_told_at).replace("Told ", "")} />}
            </dl>
            {list.by_phone > 0 ? (
              <NewsPart row={listValue(list)} part="phone" className="grid gap-1 border-b border-border p-4 sm:p-5">
                <h3 className="flex items-center gap-2 text-sm font-medium text-foreground"><TitleIcon icon={Phone} />{phoneText(list.by_phone)}</h3>
                <p className="text-sm text-pretty text-muted-foreground">
                  This can be bought now, and no email reaches them. {manage ? "Download the list for their numbers, call or message them, then press Mark as told." : "Only owners and admins see their numbers and tell them."}
                </p>
              </NewsPart>
            ) : null}
            {download.error ? <p role="alert" className="px-4 pt-4 text-sm text-danger sm:px-5">{errorMessage(download.error)}</p> : null}
            <NewsPart row={listValue(list)} part="joins" className="grid gap-4 p-4 sm:p-5">
              <h3 className="flex items-center gap-2 text-sm font-medium text-foreground"><TitleIcon icon={ChartColumn} />Joins per day</h3>
              <DateRangeField value={range} onChange={setRange} />
              {days.error ? (
                <p role="alert" className="text-sm text-danger">{errorMessage(days.error)}</p>
              ) : days.data ? (
                <>
                  <p className="text-sm text-muted-foreground">{days.data.total === 1 ? "1 person joined in these days." : `${days.data.total} people joined in these days.`}</p>
                  <DayBars days={days.data.days} />
                </>
              ) : (
                <DaysSkeleton />
              )}
              {manage ? (
                <p className="text-xs text-muted-foreground">
                  {batch
                    ? "Everyone here asked to hear of every new batch, from a signup on the store or on their account. People who joined one product's list are not here."
                    : "The download holds only people who agreed to be contacted or asked to be told about this one."}
                </p>
              ) : null}
            </NewsPart>
          </>
        ) : null}
      </DetailSheet>
      <ConfirmDialog
        open={asking}
        onOpenChange={(o) => !o && !told.isPending && setAsking(false)}
        title="Mark this list as told?"
        description="Everyone on it now is marked as told today. People who join later stay untold. Nothing changes on the store."
        confirmLabel="Mark as told"
        pendingLabel="Marking"
        pending={told.isPending}
        error={told.error ? errorMessage(told.error) : null}
        onConfirm={() => told.mutate(undefined, { onSuccess: (r) => { showDone(markedText(r.marked)); setAsking(false); } })}
      />
      <p role="status" aria-live="polite" className="sr-only">{done}</p>
    </>
  );
}
