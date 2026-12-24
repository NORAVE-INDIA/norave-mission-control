"use client";

import { AnimatePresence, motion } from "motion/react";
import { CalendarClock, ChartColumn, Eye, Hourglass, MousePointerClick, PieChart, Plug, Search, SearchCheck, SearchX, Trophy, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useMemo } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Panel } from "@/components/shared/panel";
import { Reveal } from "@/components/shared/reveal";
import { Button, buttonVariants } from "@/components/ui/button";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { formatDay } from "@/lib/format";
import { duration, ease, easeInOut } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { useGoogleSearch } from "../api/hooks";
import type { GoogleSearch } from "../api/schemas";
import { googleResultsHref, googleState, placeWords, type GoogleState } from "../lib/google";
import { addDays, parseRange, presetRange, type Range } from "../lib/visits";
import { DaysChart, type DaySeries } from "./charts/days-chart";
import { RankBars } from "./charts/rank-bars";
import { ShareDonut } from "./charts/share-donut";
import { DateRangeField } from "./date-range-field";
import { GoogleSearchTable } from "./google-search-table";
import { RangeFailed } from "./range-failed";
import { StatStrip } from "./stat-strip";

const QUIET_LINK = "text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline";
const PLAIN: readonly DaySeries[] = ["shown", "clicks"];
const WITH_AI: readonly DaySeries[] = ["shown", "clicks", "ai_shown"];

/** The page when there are no numbers to draw: why, and the way on. `onNewest` is left out when those days are already shown. */
function NoNumbers({ state, g, onNewest }: { state: Exclude<GoogleState, "numbers">; g: GoogleSearch | undefined; onNewest?: () => void }) {
  const { can } = useSession();
  const newest = onNewest ? (
    <Button variant="outline" className="h-11 gap-2 px-4 sm:h-9" onClick={onNewest}>
      <CalendarClock aria-hidden strokeWidth={1.5} />
      Show the newest 30 days
    </Button>
  ) : undefined;
  switch (state) {
    case "connect":
      return (
        <EmptyState
          icon={SearchCheck}
          title="Google is not connected yet"
          text={`Once it is, this page shows how often Google shows the store, what people typed and who clicked.${can("integrations.manage") ? "" : " Only the owner changes integration keys."}`}
          action={
            can("integrations.manage") ? (
              <Link href="/integrations" className={cn(buttonVariants(), "h-11 gap-2 px-4 sm:h-9")}>
                <Plug aria-hidden strokeWidth={1.5} />
                Open Integrations
              </Link>
            ) : undefined
          }
        />
      );
    case "waiting":
      return <EmptyState icon={Hourglass} title="Waiting for the first numbers" text="Google is connected. The first read runs on its own and the numbers show here after it." />;
    case "outside":
      return <EmptyState icon={CalendarClock} title="No numbers for these days" text={g?.since ? `Google's numbers run from ${formatDay(g.since)} to ${formatDay(g.through)}.` : "Google has not counted them yet."} action={newest} />;
    case "quiet":
      return <EmptyState icon={SearchX} title="Google did not show the store in these days" text="New stores take a few weeks to appear in searches. Pick more days, or check back later." action={newest} />;
  }
}

/** The numbers, charts first and the full list under them. Everything is a skeleton until `g` is here. */
function Numbers({ g, range }: { g: GoogleSearch | undefined; range: Range }) {
  const days = `from=${range.from}&to=${range.to}`;
  const knowsAI = g?.days.some((d) => d.ai_shown !== null) ?? false;
  const split = useMemo(
    () =>
      g && [
        { key: "name", label: "Typed NORAVÉ", value: g.by_name },
        { key: "need", label: "Typed what they need", value: g.by_need },
        { key: "private", label: "Kept private by Google", value: g.private },
      ],
    [g],
  );
  const top = useMemo(() => g?.searches.map((s) => ({ key: s.key, label: s.name, value: s.shown, href: googleResultsHref(s.key) })), [g]);
  return (
    <div className="grid gap-4 sm:gap-6">
      <StatStrip
        items={[
          { label: "Clicks to the store", icon: MousePointerClick, value: g?.clicks, href: `/visitors?source=google&${days}` },
          { label: "Times shown", icon: Eye, value: g?.shown, href: `/google-search?${days}#google-list` },
          { label: "Average place", icon: Trophy, value: g?.place, format: placeWords, href: `/google-search?${days}&show=pages#google-list` },
        ]}
      />
      <Panel
        title="Shown and clicked per day"
        icon={ChartColumn}
        stackAction
        description="How often Google showed the store, and how often someone clicked. Google counts days in its own time zone, so they differ a little from Visitors."
        action={
          knowsAI ? (
            <Link href={`/visitors?source=ai&${days}`} className={cn(QUIET_LINK, "inline-flex min-h-11 items-center sm:min-h-0")}>
              Visits from AI assistants
            </Link>
          ) : undefined
        }
      >
        <DaysChart days={g?.days} series={knowsAI ? WITH_AI : PLAIN} label="Times shown and clicks per day" />
      </Panel>
      <div className="grid gap-4 sm:gap-6 lg:grid-cols-2">
        <Panel title="What people type" icon={PieChart} description="Times shown, by the kind of search. Google hides searches only a few people typed.">
          <ShareDonut rows={split} total="Shown" label="Times shown by kind of search" empty="No searches in these days." />
        </Panel>
        <Panel title="Searches shown most" icon={Search} description="Tap one to see Google's results for it.">
          <RankBars rows={top} label="Searches shown most" empty="Google keeps every search in these days private." />
        </Panel>
      </div>
      <GoogleSearchTable searches={g?.searches} pages={g?.pages} />
    </div>
  );
}

/** The Google search page (R8b): how often Google shows the store, for which searches, and who clicked. Read only. */
export function GoogleSearchView() {
  const { params, go } = useListParams();
  const range = parseRange(params, undefined, "30");
  const google = useGoogleSearch(range.from, range.to);
  const g = google.data;
  const state = googleState(g);
  // Without a key the last read's problem is about a key that is gone, so only the stop is said.
  const notice = g?.connected ? g.problem : g?.through ? "Google is no longer connected, so these numbers have stopped. The owner connects it again in Integrations." : "";
  // The newest 30 days Google has counted, which can end well before today.
  const newest = g?.through ? { from: addDays(g.through, -29), to: g.through } : null;
  const covered = newest !== null && range.from <= newest.from && range.to >= newest.to;
  const setDays = (r: Range) => go({ from: r.from, to: r.to, gpage: "" });
  return (
    <>
      <PageHeader title="Google search" description="How often Google shows the store, what people typed and how many clicked." />
      <div className="mb-6 flex flex-wrap items-end gap-x-6 gap-y-3">
        <DateRangeField value={range} onChange={setDays} />
        {g?.through ? <p className="text-xs text-muted-foreground sm:pb-2">Ready up to {formatDay(g.through)}. Google counts each day 2 to 3 days later.</p> : null}
      </div>
      <Reveal show={Boolean(notice)}>
        <p role="status" className="mb-6 flex items-start gap-2 border border-warning px-4 py-3 text-sm text-foreground">
          <TriangleAlert aria-hidden className="mt-0.5 size-4 shrink-0 text-warning" strokeWidth={1.5} />
          {notice}
        </p>
      </Reveal>
      {google.error && !g ? (
        <div className="border border-border">
          <RangeFailed icon={SearchCheck} title="Google's numbers did not load" error={google.error} onRetry={() => void google.refetch()} onReset={() => setDays(presetRange("7") as Range)} />
        </div>
      ) : (
        <AnimatePresence mode="wait" initial={false}>
          <motion.div
            key={state}
            initial={{ opacity: 0 }}
            animate={{ opacity: 1, transition: { duration: duration.base, ease } }}
            exit={{ opacity: 0, transition: { duration: duration.fast, ease: easeInOut } }}
          >
            {state === "numbers" ? (
              <div className={cn("transition-opacity", google.isPlaceholderData && "opacity-80")}>
                <Numbers g={g} range={range} />
              </div>
            ) : (
              <div className="border border-border">
                <NoNumbers state={state} g={g} onNewest={newest && !covered ? () => setDays(newest) : undefined} />
              </div>
            )}
          </motion.div>
        </AnimatePresence>
      )}
    </>
  );
}
