"use client";

import { Mail } from "lucide-react";
import Link from "next/link";
import { memo } from "react";

import { MonthStepper } from "@/components/shared/month-stepper";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatClock } from "@/lib/format";
import { monthLabel, thisMonth } from "@/lib/month";
import { cn } from "@/lib/utils";

import { type CalendarCampaign, type CalendarEmail, type CalendarMonth, useCalendarMonth } from "../api/calendar";
import { STATE_LABEL } from "../api/campaigns";
import { CalendarLinkCard } from "./calendar-link";

const WEEKDAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
const EMAIL_LABEL: Record<CalendarEmail["state"], string> = { draft: "Draft", scheduled: "Waits for its time", sent: "Sent", stopped: "Stopped" };

const istDay = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kolkata", year: "numeric", month: "2-digit", day: "2-digit" });
const dayName = new Intl.DateTimeFormat("en-GB", { weekday: "long", day: "numeric", month: "long", timeZone: "UTC" });
const shortDay = new Intl.DateTimeFormat("en-GB", { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" });

/** One day of the month with what happens on it. */
type Day = { day: string; date: number; campaigns: CalendarCampaign[]; emails: CalendarEmail[] };

/** The days of "2026-12", each with the campaigns that run on it and the emails timed on it (IST). */
export function daysOf(month: string, data: CalendarMonth | undefined): Day[] {
  const [y, m] = month.split("-").map(Number);
  const count = new Date(Date.UTC(y, m, 0)).getUTCDate();
  const emailsOn = new Map<string, CalendarEmail[]>();
  for (const e of data?.emails ?? []) {
    const d = istDay.format(new Date(e.at));
    emailsOn.set(d, [...(emailsOn.get(d) ?? []), e]);
  }
  return Array.from({ length: count }, (_, i) => {
    const day = `${month}-${String(i + 1).padStart(2, "0")}`;
    const campaigns = (data?.campaigns ?? []).filter((c) => c.starts_on <= day && day <= (c.ends_on ?? c.starts_on));
    return { day, date: i + 1, campaigns, emails: emailsOn.get(day) ?? [] };
  });
}

/** Empty cells before the 1st, so the 1st sits under its weekday (weeks start on Monday). */
function leadOf(month: string): number {
  const [y, m] = month.split("-").map(Number);
  return (new Date(Date.UTC(y, m - 1, 1)).getUTCDay() + 6) % 7;
}

function utcDate(day: string): Date {
  return new Date(`${day}T12:00:00Z`);
}

const page = (id: string) => `/campaigns/${encodeURIComponent(id)}`;

const CampaignChip = memo(function CampaignChip({ c }: { c: CalendarCampaign }) {
  const live = c.state === "live";
  return (
    <Link
      href={page(c.id)}
      className={cn(
        "flex min-w-0 items-center px-1.5 py-0.5 text-xs outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50",
        live ? "bg-foreground text-background" : "bg-surface-strong text-foreground ring-1 ring-border ring-inset",
      )}
    >
      <span className="truncate">{c.title}</span>
      <span className="sr-only">, {STATE_LABEL[c.state].toLowerCase()}</span>
    </Link>
  );
});

const EmailChip = memo(function EmailChip({ e }: { e: CalendarEmail }) {
  const stopped = e.state === "stopped";
  return (
    <Link
      href={page(e.campaign_id)}
      className="flex min-w-0 items-center gap-1 text-xs text-muted-foreground outline-none hover:text-foreground hover:underline focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      <Mail aria-hidden strokeWidth={1.5} className="size-3 shrink-0" />
      <span className={cn("truncate", stopped && "line-through")}>
        {formatClock(new Date(e.at))} {e.subject || e.campaign_title}
      </span>
      <span className="sr-only">
        , {EMAIL_LABEL[e.state].toLowerCase()}, for {e.campaign_title}
      </span>
    </Link>
  );
});

function DayItems({ d }: { d: Day }) {
  return (
    <div className="grid gap-1">
      {d.campaigns.map((c) => (
        <CampaignChip key={c.id} c={c} />
      ))}
      {d.emails.map((e) => (
        <EmailChip key={e.id} e={e} />
      ))}
    </div>
  );
}

/** The month as a grid, from the small screens up. */
function MonthGrid({ month, days, today }: { month: string; days: Day[]; today: string }) {
  const lead = leadOf(month);
  const trail = (7 - ((lead + days.length) % 7)) % 7;
  return (
    <div className="hidden sm:block">
      <div aria-hidden className="grid grid-cols-7 border-b border-border pb-2 text-xs tracking-label text-muted-foreground uppercase">
        {WEEKDAYS.map((w) => (
          <span key={w} className="px-2">
            {w}
          </span>
        ))}
      </div>
      <ol aria-label={monthLabel(month)} className="grid grid-cols-7 border-l border-border">
        {Array.from({ length: lead }, (_, i) => (
          <li key={`lead-${i}`} aria-hidden className="min-h-28 border-r border-b border-border bg-surface-strong/40" />
        ))}
        {days.map((d) => (
          <li key={d.day} className={cn("grid min-h-28 min-w-0 content-start gap-1.5 border-r border-b border-border p-1.5", d.day === today && "ring-1 ring-foreground ring-inset")}>
            <span className={cn("text-xs tabular-nums", d.day === today ? "font-semibold text-foreground" : "text-muted-foreground")}>
              <span aria-hidden>{d.date}</span>
              <span className="sr-only">
                {dayName.format(utcDate(d.day))}
                {d.day === today ? ", today" : ""}
              </span>
            </span>
            <DayItems d={d} />
          </li>
        ))}
        {Array.from({ length: trail }, (_, i) => (
          <li key={`trail-${i}`} aria-hidden className="min-h-28 border-r border-b border-border bg-surface-strong/40" />
        ))}
      </ol>
    </div>
  );
}

/** On a phone: only the days that have something, one under the other. */
function MonthAgenda({ month, days, today }: { month: string; days: Day[]; today: string }) {
  const busy = days.filter((d) => d.campaigns.length > 0 || d.emails.length > 0);
  if (busy.length === 0) return null;
  return (
    <ol aria-label={monthLabel(month)} className="grid border-t border-border sm:hidden">
      {busy.map((d) => (
        <li key={d.day} className="grid grid-cols-[7rem_1fr] gap-3 border-b border-border py-3">
          <span className={cn("flex h-11 items-center text-xs whitespace-nowrap tracking-label uppercase", d.day === today ? "font-semibold text-foreground" : "text-muted-foreground")}>
            {shortDay.format(utcDate(d.day))}
            {d.day === today ? <span className="sr-only">, today</span> : null}
          </span>
          {/* A finger needs the full 44 px a link here. */}
          <div className="min-w-0 [&_a]:min-h-11">
            <DayItems d={d} />
          </div>
        </li>
      ))}
    </ol>
  );
}

/** Loading: a month of cells as the grid looks; lines on a phone. */
export function CalendarSkeleton() {
  return (
    <div aria-busy aria-label="Loading">
      <div className="hidden grid-cols-7 border-l border-border sm:grid">
        {Array.from({ length: 35 }, (_, i) => (
          <div key={i} className="grid min-h-28 content-start gap-1.5 border-r border-b border-border p-1.5">
            <Skeleton className="h-3 w-4" />
            {i % 3 === 0 ? <Skeleton className={cn("h-4", skeletonWidth(i))} /> : null}
          </div>
        ))}
      </div>
      <div className="grid gap-3 sm:hidden">
        {Array.from({ length: 5 }, (_, i) => (
          <div key={i} className="grid grid-cols-[7rem_1fr] gap-3">
            <Skeleton className="h-3 w-16" />
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
          </div>
        ))}
      </div>
    </div>
  );
}

/**
 * The Calendar tab (15e): each month's campaign days and the times their emails go (IST), every one opening its
 * campaign; and the member's own Google Calendar link under it. Weeks start on Monday.
 */
export function CampaignCalendar({ month, onMonth }: { month: string; onMonth: (month: string) => void }) {
  const data = useCalendarMonth(month);
  const today = istDay.format(new Date());
  const shown = data.data?.month === month ? data.data : undefined;
  const days = daysOf(month, shown);
  const empty = shown !== undefined && shown.campaigns.length === 0 && shown.emails.length === 0;
  return (
    <div className="grid gap-8">
      <section aria-label="Campaign calendar" className="grid gap-3">
        <MonthStepper month={month} onChange={(m) => onMonth(m || thisMonth())} future className="flex flex-wrap items-center gap-2" />
        {data.error && !shown ? (
          <p role="alert" className="text-sm text-danger">
            {errorMessage(data.error)}
          </p>
        ) : !shown ? (
          <CalendarSkeleton />
        ) : (
          <>
            <MonthGrid month={month} days={days} today={today} />
            <MonthAgenda month={month} days={days} today={today} />
            {/* Under the grid, so stepping to an empty month moves nothing. */}
            {empty ? <p className="text-sm text-muted-foreground">No campaign days or emails in {monthLabel(month)}.</p> : null}
            <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
              <span className="flex items-center gap-1.5">
                <span aria-hidden className="size-3 bg-foreground" />
                Live campaign
              </span>
              <span className="flex items-center gap-1.5">
                <span aria-hidden className="size-3 bg-surface-strong ring-1 ring-border ring-inset" />
                Other campaign days
              </span>
              <span className="flex items-center gap-1.5">
                <Mail aria-hidden strokeWidth={1.5} className="size-3" />
                Email at its time, IST
              </span>
            </p>
          </>
        )}
      </section>
      <CalendarLinkCard />
    </div>
  );
}
