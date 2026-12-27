"use client";

import { ArrowUpRight, ChartColumn, PartyPopper, TreePine } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import Link from "next/link";
import { useMemo, useState, type ReactNode } from "react";

import { Bar } from "@/components/charts/bar";
import { BarChart } from "@/components/charts/bar-chart";
import { BarXAxis } from "@/components/charts/bar-x-axis";
import { Grid } from "@/components/charts/grid";
import { ChartTooltip } from "@/components/charts/tooltip";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { Reveal } from "@/components/shared/reveal";
import { TitleIcon } from "@/components/shared/title-icon";
import { Skeleton } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useSeasonResult } from "@/features/visits/api/hooks";
import type { SeasonResult } from "@/features/visits/api/schemas";
import { DaysChartSkeleton } from "@/features/visits/components/charts/days-chart";
import { CountUp } from "@/features/visits/components/count-up";
import { dayLabel } from "@/features/visits/lib/charts";
import { duration, ease, easeInOut } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { LOOKS } from "../lib/season-form";
import { besideWords, spanWords } from "../lib/season-result";
import { OutLink } from "./season-cards";

const ICONS = { christmas: TreePine, new_year: PartyPopper } as const;
const FIGURES = [
  { what: "visits", label: "Visits", page: "/visitors" },
  { what: "products", label: "Opened a product", page: "/funnel" },
  { what: "bags", label: "Joined a list or added to the bag", page: "/funnel" },
] as const;
/** The chart's bars: every day belongs to one of them, so they are stacked and only one shows. */
const BARS = [
  { key: "everyday", look: "", label: "Everyday look", color: "var(--chart-3)", swatch: "bg-chart-3" },
  { key: "christmas", look: "christmas", label: "Christmas", color: "var(--chart-1)", swatch: "bg-chart-1" },
  { key: "new_year", look: "new_year", label: "New Year", color: "var(--chart-2)", swatch: "bg-chart-2" },
] as const;

const range = (d: { from: string; to: string }) => `from=${d.from}&to=${d.to}`;
const visits = (n: number) => `${n.toLocaleString("en-IN")} ${n === 1 ? "visit" : "visits"}`;

/** What each look did (W6): its visits, and how many of them opened and kept a piece, beside the days before. */
export function SeasonResultCard() {
  const allowed = useSession().can("analytics.view");
  const result = useSeasonResult(allowed);
  if (!allowed) return null;
  return (
    <section id="season-result" aria-labelledby="season-result-title" className="scroll-mt-20 border border-border bg-background">
      <header className="border-b border-border px-4 py-3 sm:px-5">
        <h2 id="season-result-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={ChartColumn} />What it did</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">Visits while each look was on the store, beside the days before it.</p>
      </header>
      {result.data ? (
        result.data.looks.length > 0 ? <Result result={result.data} /> : <EmptyState icon={ChartColumn} title="Nothing to show yet" text="The numbers start once a look has been on the store for an hour." />
      ) : result.error ? (
        <LoadFailed icon={ChartColumn} title="The season's numbers did not load" error={result.error} onRetry={() => void result.refetch()} />
      ) : (
        <ResultSkeleton />
      )}
    </section>
  );
}

function Result({ result: { looks, midnight, days } }: { result: SeasonResult }) {
  // The look on now, or the last one that was, until another is picked.
  const [picked, setPicked] = useState<string | null>(null);
  const shown = looks.find((l) => l.look === picked) ?? looks.find((l) => l.running) ?? looks[looks.length - 1];
  const options = LOOKS.filter((l) => looks.some((r) => r.look === l.id)).map((l) => ({ value: l.id, label: l.name, icon: ICONS[l.id] }));
  const name = LOOKS.find((l) => l.id === shown.look)?.name;
  return (
    <div className="@container grid gap-5 p-4 sm:p-5">
      {options.length > 1 ? <ChoiceToggle label="Which look" options={options} value={shown.look} onChange={setPicked} /> : null}
      <Swap id={shown.look} className="grid gap-4">
        <p className="text-sm text-pretty text-foreground">
          {options.length > 1 ? null : <span className="text-muted-foreground">{name}, </span>}
          <span>{spanWords(shown)}</span>
        </p>
        <div className="grid divide-y divide-border border-y border-border @xl:grid-cols-3 @xl:divide-x @xl:divide-y-0">
          {FIGURES.map((f) => (
            <Link key={f.what} href={`${f.page}?${range(shown)}`} className="group grid content-start gap-1.5 py-4 outline-none focus-visible:ring-2 focus-visible:ring-ring @xl:row-span-3 @xl:grid-rows-subgrid @xl:px-4 @xl:first:pl-0">
              <span className="flex items-start justify-between gap-2 text-sm text-foreground">
                {f.label}
                <ArrowUpRight aria-hidden strokeWidth={1.5} className="mt-0.5 size-3.5 shrink-0 text-muted-foreground transition-colors duration-150 group-hover:text-foreground" />
              </span>
              <CountUp value={shown[f.what]} className="font-display text-3xl leading-none text-foreground tabular-nums" />
              <span className="text-sm text-pretty text-muted-foreground">{besideWords(f.what, shown, shown.before)}</span>
            </Link>
          ))}
        </div>
      </Swap>
      {/* Fewer bars than this say no more than the figures above. */}
      {days.length > 4 ? <LookChart days={days} /> : null}
      {/* Last, so the chart stays put when a look with more to say is picked. */}
      <div className="flex flex-wrap gap-x-5">
        <Swap id={shown.look}>
          {shown.lights_off > 0 ? <OutLink href={`/visitors?${range(shown)}&did=lights_off`}>{`${visits(shown.lights_off)} switched the lights off`}</OutLink> : <p className="inline-flex min-h-11 items-center text-sm text-muted-foreground sm:min-h-9">No one switched the lights off.</p>}
        </Swap>
        {midnight ? (
          <Reveal show={shown.look === "new_year"} className="flex flex-wrap gap-x-5">
            {midnight.seen > 0 ? <OutLink href={`/visitors?${range(midnight)}&did=midnight_seen`}>{`${visits(midnight.seen)} saw midnight through`}</OutLink> : null}
            {midnight.skipped > 0 ? <OutLink href={`/visitors?${range(midnight)}&did=midnight_skipped`}>{`${visits(midnight.skipped)} ended it early`}</OutLink> : null}
          </Reveal>
        ) : null}
      </div>
    </div>
  );
}

/** One look's words and numbers giving way to the other's. */
function Swap({ id, className, children }: { id: string; className?: string; children: ReactNode }) {
  return (
    <AnimatePresence mode="wait" initial={false}>
      <motion.div key={id} initial={{ opacity: 0 }} animate={{ opacity: 1, transition: { duration: duration.base, ease } }} exit={{ opacity: 0, transition: { duration: duration.fast / 2, ease: easeInOut } }} className={className}>
        {children}
      </motion.div>
    </AnimatePresence>
  );
}

/** Visits each day, from the days before to the last day of a look, each bar shaded by the look on that day. */
function LookChart({ days }: { days: SeasonResult["days"] }) {
  const data = useMemo(() => days.map((d) => ({ name: dayLabel(d.day), ...Object.fromEntries(BARS.map((b) => [b.key, b.look === d.look ? d.visits : 0])) })), [days]);
  const most = days.reduce((a, b) => (b.visits > a.visits ? b : a));
  const used = BARS.filter((b) => days.some((d) => d.look === b.look));
  const said = most.visits > 0 ? `Most in a day: ${visits(most.visits)} on ${dayLabel(most.day)}.` : "Nobody came in these days.";
  return (
    <figure aria-label={`Visits each day. ${said}`} className="m-0 grid gap-2">
      <p className="flex flex-wrap justify-between gap-x-4 text-sm text-foreground">
        Visits each day
        <span className="text-muted-foreground">{said}</span>
      </p>
      <BarChart data={data} stacked aspectRatio="auto" className="h-48 sm:h-56" barGap={days.length < 10 ? 0.6 : 0.25} animationDuration={700} margin={{ left: 12, right: 12, top: 12, bottom: 32 }}>
        <Grid horizontal />
        {used.map((b) => <Bar key={b.key} dataKey={b.key} fill={b.color} lineCap={0} />)}
        <BarXAxis maxLabels={{ base: 4, sm: 7 }} />
        <ChartTooltip showDatePill={false} showDots={false} rows={(p) => used.filter((b) => days.find((d) => dayLabel(d.day) === p.name)?.look === b.look).map((b) => ({ color: b.color, label: b.label, value: Number(p[b.key]).toLocaleString("en-IN") }))} />
      </BarChart>
      <figcaption className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
        {used.map((b) => (
          <span key={b.key} className="inline-flex items-center gap-1.5">
            <span aria-hidden className={cn("size-2", b.swatch)} />
            {b.label}
          </span>
        ))}
      </figcaption>
    </figure>
  );
}

const W = ["w-24", "w-32", "w-40"];

function ResultSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="@container grid gap-5 p-4 sm:p-5">
      <Skeleton className="h-4 w-52" />
      <div className="grid divide-y divide-border border-y border-border @xl:grid-cols-3 @xl:divide-x @xl:divide-y-0">
        {W.map((w) => (
          <div key={w} className="grid gap-2.5 py-4 @xl:px-4 @xl:first:pl-0">
            <Skeleton className={cn("h-3.5", w)} />
            <Skeleton className="h-8 w-14" />
            <Skeleton className="h-3.5 w-36" />
          </div>
        ))}
      </div>
      <DaysChartSkeleton className="h-48 sm:h-56" />
    </div>
  );
}
